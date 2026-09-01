#!/usr/bin/env python3
"""Collect a source-traceable public corpus without authenticating or bypassing controls.

The collector validates stable account IDs where the platform exposes them. It writes
JSONL to an ignored cache directory by default; distilled principles, not copied corpus
text, belong in the skill references.
"""

from __future__ import annotations

import argparse
import hashlib
import html
from html.parser import HTMLParser
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import time
from datetime import datetime, timezone
from typing import Any, Iterable
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import Request, urlopen


SKILL_ROOT = Path(__file__).resolve().parents[1]
DEFAULT_MANIFEST = SKILL_ROOT / "references" / "source-manifest.json"
DEFAULT_REGISTRY = SKILL_ROOT / "references" / "account-registry.json"
DEFAULT_OUTPUT = Path.cwd() / ".cache" / "shengjing-corpus" / "corpus.jsonl"
USER_AGENT = "cny-warden-public-corpus/1.0 (+source research; no authentication)"
INVESTMENT_KEYWORDS = (
    "投资", "股票", "估值", "市盈率", "市净率", "组合", "仓位", "持有",
    "买入", "卖出", "重仓", "分散", "杠杆", "增长", "收益", "再平衡",
    "交易系统", "护城河", "股东", "公司", "风险", "PE", "PB", "PEG",
)


def now_iso() -> str:
    return datetime.now(timezone.utc).replace(microsecond=0).isoformat()


def normalize_text(value: str) -> str:
    value = html.unescape(value).replace("\u200b", "")
    value = re.sub(r"[ \t\r\f\v]+", " ", value)
    value = re.sub(r"\n[ \t]+", "\n", value)
    value = re.sub(r"\n{3,}", "\n\n", value)
    return value.strip()


class VisibleTextParser(HTMLParser):
    SKIP_TAGS = {"script", "style", "noscript", "svg", "canvas"}
    BREAK_TAGS = {"p", "div", "br", "li", "h1", "h2", "h3", "h4", "tr", "section", "article"}

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.skip_depth = 0
        self.parts: list[str] = []
        self.title_parts: list[str] = []
        self.in_title = False
        self.meta: dict[str, str] = {}

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        tag = tag.lower()
        attributes = {key.lower(): value or "" for key, value in attrs}
        if tag in self.SKIP_TAGS:
            self.skip_depth += 1
        if tag == "title":
            self.in_title = True
        if tag == "meta":
            key = attributes.get("property") or attributes.get("name")
            content = attributes.get("content")
            if key and content:
                self.meta[key.lower()] = content
        if tag in self.BREAK_TAGS and self.parts and self.parts[-1] != "\n":
            self.parts.append("\n")

    def handle_endtag(self, tag: str) -> None:
        tag = tag.lower()
        if tag in self.SKIP_TAGS and self.skip_depth:
            self.skip_depth -= 1
        if tag == "title":
            self.in_title = False
        if tag in self.BREAK_TAGS and self.parts and self.parts[-1] != "\n":
            self.parts.append("\n")

    def handle_data(self, data: str) -> None:
        if self.skip_depth:
            return
        if self.in_title:
            self.title_parts.append(data)
        if data.strip():
            self.parts.append(data)

    @property
    def text(self) -> str:
        return normalize_text("".join(self.parts))

    @property
    def title(self) -> str:
        return normalize_text(self.meta.get("og:title") or "".join(self.title_parts))


def html_to_text(value: str) -> str:
    parser = VisibleTextParser()
    parser.feed(value)
    return parser.text


def fetch_bytes(url: str, timeout: float) -> tuple[bytes, str, str]:
    request = Request(
        url,
        headers={
            "User-Agent": USER_AGENT,
            "Accept": "application/json,text/html,application/xhtml+xml;q=0.9,*/*;q=0.8",
        },
    )
    with urlopen(request, timeout=timeout) as response:
        return response.read(), response.headers.get_content_charset() or "utf-8", response.geturl()


def fetch_json(url: str, timeout: float) -> dict[str, Any]:
    payload, charset, _ = fetch_bytes(url, timeout)
    return json.loads(payload.decode(charset, errors="replace"))


def base_record(source: dict[str, Any], url: str) -> dict[str, Any]:
    return {
        "source_id": source["id"],
        "platform": source["platform"],
        "url": url,
        "fetched_at": now_iso(),
        "identity_status": source.get("identity_status", "unknown"),
        "attribution_tier": source.get("attribution_tier", "low"),
        "topics": source.get("topics", []),
    }


def finalize(record: dict[str, Any], text: str, include_text: bool, excerpt_chars: int) -> dict[str, Any]:
    text = normalize_text(text)
    record["sha256"] = hashlib.sha256(text.encode("utf-8")).hexdigest()
    record["text_length"] = len(text)
    record["excerpt"] = text[:excerpt_chars]
    if include_text:
        record["text"] = text
    return record


def collect_html(source: dict[str, Any], timeout: float, include_text: bool, excerpt_chars: int) -> list[dict[str, Any]]:
    payload, charset, final_url = fetch_bytes(source["url"], timeout)
    page = payload.decode(charset, errors="replace")
    parser = VisibleTextParser()
    parser.feed(page)
    if "_waf_" in page[:2000] or parser.text.startswith('{"_waf_'):
        raise ValueError("Page returned an access-control challenge instead of public article text")
    if len(parser.text) < max(80, len(parser.title) + 40):
        raise ValueError("Page yielded a title but no usable public article text")
    record = base_record(source, final_url)
    account_id = str(source.get("account_id") or "")
    validation = (
        {"status": "stable_id_in_curated_url", "expected": account_id}
        if account_id and account_id in final_url
        else {"status": "curated_url", "reason": "No stable author ID was exposed by this page."}
    )
    record.update(
        {
            "title": parser.title,
            "author": parser.meta.get("author") or parser.meta.get("article:author"),
            "published_at": parser.meta.get("article:published_time"),
            "account_id": account_id or None,
            "validation": validation,
        }
    )
    return [finalize(record, parser.text, include_text, excerpt_chars)]


def zhihu_api_url(answer_id: str) -> str:
    return f"https://www.zhihu.com/api/v4/answers/{answer_id}?include=content%2Cauthor"


def parse_zhihu_answer(source: dict[str, Any], payload: dict[str, Any], include_text: bool, excerpt_chars: int) -> dict[str, Any]:
    author = payload.get("author") or {}
    actual_id = str(author.get("id") or "")
    expected_id = str(source.get("account_id") or "")
    if not expected_id or actual_id != expected_id:
        raise ValueError(f"Zhihu author mismatch: expected {expected_id!r}, got {actual_id!r}")
    record = base_record(source, source["url"])
    record.update(
        {
            "title": (payload.get("question") or {}).get("title"),
            "author": author.get("name"),
            "account_id": actual_id,
            "published_at": payload.get("created_time"),
            "validation": {"status": "stable_id_match", "expected": expected_id, "actual": actual_id},
        }
    )
    return finalize(record, html_to_text(str(payload.get("content") or "")), include_text, excerpt_chars)


def collect_zhihu(source: dict[str, Any], timeout: float, include_text: bool, excerpt_chars: int) -> list[dict[str, Any]]:
    payload = fetch_json(zhihu_api_url(str(source["answer_id"])), timeout)
    return [parse_zhihu_answer(source, payload, include_text, excerpt_chars)]


def weibo_api_url(uid: str, page: int) -> str:
    query = urlencode({"type": "uid", "value": uid, "containerid": f"107603{uid}", "page": page})
    return f"https://m.weibo.cn/api/container/getIndex?{query}"


def iter_weibo_posts(payload: dict[str, Any]) -> Iterable[dict[str, Any]]:
    for card in ((payload.get("data") or {}).get("cards") or []):
        post = card.get("mblog") if isinstance(card, dict) else None
        if isinstance(post, dict):
            yield post


def parse_weibo_feed(
    source: dict[str, Any], payload: dict[str, Any], include_text: bool, excerpt_chars: int, investment_only: bool
) -> list[dict[str, Any]]:
    expected_id = str(source.get("account_id") or "")
    records: list[dict[str, Any]] = []
    for post in iter_weibo_posts(payload):
        user = post.get("user") or {}
        actual_id = str(user.get("id") or "")
        if actual_id != expected_id:
            raise ValueError(f"Weibo author mismatch: expected {expected_id!r}, got {actual_id!r}")
        text = html_to_text(str(post.get("text") or ""))
        if investment_only and not any(keyword.lower() in text.lower() for keyword in INVESTMENT_KEYWORDS):
            continue
        post_id = str(post.get("id") or post.get("mid") or "")
        url = f"https://weibo.com/{expected_id}/{post.get('bid')}" if post.get("bid") else source["url"]
        record = base_record(source, url)
        record["source_id"] = f"{source['id']}:{post_id}"
        record.update(
            {
                "title": text[:80],
                "author": user.get("screen_name"),
                "account_id": actual_id,
                "published_at": post.get("created_at"),
                "validation": {"status": "stable_id_match", "expected": expected_id, "actual": actual_id},
            }
        )
        records.append(finalize(record, text, include_text, excerpt_chars))
    return records


def collect_weibo(
    source: dict[str, Any], timeout: float, include_text: bool, excerpt_chars: int, investment_only: bool, max_pages: int
) -> list[dict[str, Any]]:
    records: list[dict[str, Any]] = []
    pages = min(int(source.get("pages", 1)), max_pages)
    for page in range(1, pages + 1):
        payload = fetch_json(weibo_api_url(str(source["account_id"]), page), timeout)
        if payload.get("ok") != 1:
            raise ValueError(f"Weibo API returned ok={payload.get('ok')!r}")
        records.extend(parse_weibo_feed(source, payload, include_text, excerpt_chars, investment_only))
    return records


def load_json(path: Path) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as handle:
        return json.load(handle)


def excluded_urls(registry: dict[str, Any]) -> set[str]:
    return {
        str(account.get("canonical_url"))
        for account in registry.get("accounts", [])
        if str(account.get("status", "")).startswith("excluded") and account.get("canonical_url")
    }


def allowed_account_ids(registry: dict[str, Any]) -> dict[str, set[str]]:
    allowed: dict[str, set[str]] = {}
    for account in registry.get("accounts", []):
        stable_id = account.get("stable_id")
        status = str(account.get("status", ""))
        if stable_id and not status.startswith("excluded"):
            allowed.setdefault(str(account.get("platform")), set()).add(str(stable_id))
    return allowed


def url_is_excluded(url: str, denied: set[str]) -> bool:
    normalized = url.rstrip("/")
    return any(normalized == item.rstrip("/") or normalized.startswith(item.rstrip("/") + "/") for item in denied)


def select_sources(manifest: dict[str, Any], selected_ids: list[str]) -> list[dict[str, Any]]:
    sources = manifest.get("sources") or []
    if not selected_ids:
        return sources
    by_id = {source["id"]: source for source in sources}
    missing = [source_id for source_id in selected_ids if source_id not in by_id]
    if missing:
        raise ValueError("Unknown source id(s): " + ", ".join(missing))
    return [by_id[source_id] for source_id in selected_ids]


def atomic_write_jsonl(path: Path, records: list[dict[str, Any]]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    descriptor, temporary_name = tempfile.mkstemp(prefix=path.name + ".", dir=path.parent)
    try:
        with os.fdopen(descriptor, "w", encoding="utf-8") as handle:
            for record in records:
                handle.write(json.dumps(record, ensure_ascii=False, sort_keys=True) + "\n")
        os.replace(temporary_name, path)
    except Exception:
        try:
            os.unlink(temporary_name)
        except FileNotFoundError:
            pass
        raise


def run_self_test() -> None:
    source = {
        "id": "test",
        "platform": "zhihu",
        "url": "https://www.zhihu.com/answer/1",
        "account_id": "author-1",
        "identity_status": "confirmed",
        "attribution_tier": "first_party",
    }
    payload = {
        "author": {"id": "author-1", "name": "盛京剑客"},
        "question": {"title": "测试"},
        "content": "<p>组合与估值</p>",
    }
    record = parse_zhihu_answer(source, payload, False, 120)
    assert record["validation"]["status"] == "stable_id_match"
    assert record["excerpt"] == "组合与估值"

    weibo_source = dict(source, platform="weibo", account_id="42")
    weibo_payload = {"data": {"cards": [{"mblog": {"id": 7, "text": "<p>组合风险</p>", "user": {"id": 42}}}]}}
    assert len(parse_weibo_feed(weibo_source, weibo_payload, False, 120, True)) == 1
    assert url_is_excluded("https://xueqiu.com/u/9908169081", {"https://xueqiu.com/u/9908169081"})
    assert allowed_account_ids({"accounts": [{"platform": "zhihu", "status": "confirmed", "stable_id": "author-1"}]}) == {
        "zhihu": {"author-1"}
    }
    print("self-test: ok")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=DEFAULT_MANIFEST)
    parser.add_argument("--registry", type=Path, default=DEFAULT_REGISTRY)
    parser.add_argument("--output", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--source", action="append", default=[], help="Collect only this source id; repeatable.")
    parser.add_argument("--timeout", type=float, default=20.0)
    parser.add_argument("--delay", type=float, default=1.0, help="Delay between sources in seconds.")
    parser.add_argument("--max-weibo-pages", type=int, default=1)
    parser.add_argument("--excerpt-chars", type=int, default=280)
    parser.add_argument("--metadata-only", action="store_true", help="Omit full text while retaining hashes and excerpts.")
    parser.add_argument("--all-topics", action="store_true", help="Do not keyword-filter Weibo posts.")
    parser.add_argument("--strict", action="store_true", help="Exit non-zero if any source fails.")
    parser.add_argument("--list-sources", action="store_true")
    parser.add_argument("--self-test", action="store_true")
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    if args.self_test:
        run_self_test()
        return 0

    manifest = load_json(args.manifest)
    registry = load_json(args.registry)
    sources = select_sources(manifest, args.source)
    if args.list_sources:
        for source in sources:
            print(f"{source['id']}\t{source['platform']}\t{source['kind']}\t{source['url']}")
        return 0

    denied = excluded_urls(registry)
    allowed_ids = allowed_account_ids(registry)
    records: list[dict[str, Any]] = []
    errors: list[dict[str, str]] = []
    for index, source in enumerate(sources):
        if url_is_excluded(source["url"], denied):
            errors.append({"source_id": source["id"], "error": "URL is excluded by account registry"})
            continue
        account_id = str(source.get("account_id") or "")
        if account_id and account_id not in allowed_ids.get(source["platform"], set()):
            errors.append({"source_id": source["id"], "error": "Account ID is not allowed by account registry"})
            continue
        try:
            if source["kind"] == "zhihu_answer":
                found = collect_zhihu(source, args.timeout, not args.metadata_only, args.excerpt_chars)
            elif source["kind"] == "weibo_feed":
                found = collect_weibo(
                    source,
                    args.timeout,
                    not args.metadata_only,
                    args.excerpt_chars,
                    not args.all_topics,
                    args.max_weibo_pages,
                )
            elif source["kind"] == "html":
                found = collect_html(source, args.timeout, not args.metadata_only, args.excerpt_chars)
            else:
                raise ValueError(f"Unsupported source kind: {source['kind']}")
            records.extend(found)
            print(f"ok {source['id']}: {len(found)} record(s)", file=sys.stderr)
        except (HTTPError, URLError, TimeoutError, ValueError, json.JSONDecodeError) as error:
            errors.append({"source_id": source["id"], "error": str(error)})
            print(f"error {source['id']}: {error}", file=sys.stderr)
        if index + 1 < len(sources) and args.delay > 0:
            time.sleep(args.delay)

    records.sort(key=lambda item: (item["platform"], item["source_id"]))
    atomic_write_jsonl(args.output, records)
    summary = {
        "output": str(args.output),
        "records": len(records),
        "errors": errors,
        "generated_at": now_iso(),
    }
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 1 if args.strict and errors else 0


if __name__ == "__main__":
    raise SystemExit(main())
