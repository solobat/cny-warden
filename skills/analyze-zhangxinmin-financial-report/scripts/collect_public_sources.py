#!/usr/bin/env python3
"""Collect allowlisted public sources for the Zhang Xinmin analysis skill.

The output is research provenance, not company-report evidence. The default cache
directory is ignored by git so copyrighted article text is not committed.
"""

from __future__ import annotations

import argparse
import hashlib
import html
import json
import re
import shutil
import subprocess
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
MANIFEST = ROOT / "references" / "source-manifest.json"
REGISTRY = ROOT / "references" / "author-registry.json"
DEFAULT_OUTPUT = ROOT.parent.parent / ".cache" / "zhangxinmin-sources" / "corpus.jsonl"
USER_AGENT = "CNY-Warden-Public-Source-Collector/1.0 (+research provenance)"
MAX_BYTES = 20 * 1024 * 1024


def compact_space(value: str) -> str:
    return re.sub(r"\s+", " ", value).strip()


class HTMLTextExtractor:
    """Dependency-free, conservative HTML to text conversion."""

    @staticmethod
    def extract(raw: bytes, content_type: str) -> str:
        charset_match = re.search(r"charset=([\w-]+)", content_type, re.I)
        encodings = [charset_match.group(1)] if charset_match else []
        encodings += ["utf-8", "gb18030"]
        decoded = None
        for encoding in encodings:
            try:
                decoded = raw.decode(encoding)
                break
            except (UnicodeDecodeError, LookupError):
                continue
        if decoded is None:
            decoded = raw.decode("utf-8", errors="replace")
        decoded = re.sub(r"(?is)<(script|style|noscript).*?>.*?</\1>", " ", decoded)
        decoded = re.sub(r"(?i)<br\s*/?>|</p>|</div>|</li>|</h[1-6]>", "\n", decoded)
        decoded = re.sub(r"(?s)<[^>]+>", " ", decoded)
        return compact_space(html.unescape(decoded))


def read_json(path: Path) -> dict:
    with path.open("r", encoding="utf-8") as handle:
        return json.load(handle)


def validate_configuration(manifest: dict, registry: dict) -> None:
    allowed = set(registry["allowed_domains"])
    seen: set[str] = set()
    for source in manifest["sources"]:
        source_id = source["id"]
        if source_id in seen:
            raise ValueError(f"duplicate source id: {source_id}")
        seen.add(source_id)
        host = urllib.parse.urlparse(source["url"]).hostname
        if host not in allowed:
            raise ValueError(f"non-allowlisted host for {source_id}: {host}")
        if source["kind"] not in {"html", "pdf"}:
            raise ValueError(f"unsupported kind for {source_id}: {source['kind']}")
        if not source.get("required_markers"):
            raise ValueError(f"identity/content markers missing for {source_id}")


def fetch(url: str) -> tuple[bytes, str, str]:
    request = urllib.request.Request(url, headers={"User-Agent": USER_AGENT})
    with urllib.request.urlopen(request, timeout=30) as response:
        chunks: list[bytes] = []
        size = 0
        while True:
            chunk = response.read(65536)
            if not chunk:
                break
            size += len(chunk)
            if size > MAX_BYTES:
                raise ValueError(f"source exceeds {MAX_BYTES} bytes")
            chunks.append(chunk)
        return b"".join(chunks), response.headers.get("Content-Type", ""), response.geturl()


def pdf_to_text(raw: bytes) -> tuple[str, str | None]:
    executable = shutil.which("pdftotext")
    if executable:
        with tempfile.TemporaryDirectory(prefix="zhangxinmin-source-") as temp_dir:
            source_path = Path(temp_dir) / "source.pdf"
            source_path.write_bytes(raw)
            result = subprocess.run(
                [executable, "-layout", str(source_path), "-"],
                check=False,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                timeout=30,
            )
        if result.returncode == 0:
            return compact_space(result.stdout.decode("utf-8", errors="replace")), None
    try:
        from io import BytesIO
        from pypdf import PdfReader  # type: ignore[import-not-found]

        reader = PdfReader(BytesIO(raw))
        extracted = " ".join(page.extract_text() or "" for page in reader.pages)
        return compact_space(extracted), None
    except ImportError:
        return "", "no PDF text extractor available; install pdftotext or pypdf"
    except Exception as exc:  # malformed/encrypted PDFs should fail identity validation
        return "", f"PDF extraction failed: {exc}"


def collect(source: dict, metadata_only: bool) -> dict:
    raw, content_type, final_url = fetch(source["url"])
    errors: list[str] = []
    warnings: list[str] = []
    digest = hashlib.sha256(raw).hexdigest()
    if source["kind"] == "pdf":
        if not raw.startswith(b"%PDF"):
            raise ValueError("expected PDF signature")
        extracted, extraction_error = pdf_to_text(raw)
        if extraction_error:
            warnings.append(extraction_error)
    else:
        extracted = HTMLTextExtractor.extract(raw, content_type)
    expected_digest = source.get("expected_sha256")
    if expected_digest and digest != expected_digest:
        errors.append(f"SHA-256 mismatch: expected {expected_digest}, got {digest}")
    if extracted:
        missing = [marker for marker in source["required_markers"] if marker not in extracted]
        if missing:
            errors.append("missing required markers: " + ", ".join(missing))
    elif not expected_digest:
        errors.append("content markers could not be validated and no pinned SHA-256 is configured")
    elif not errors:
        warnings.append("identity validated by pinned SHA-256 because text extraction was unavailable")
    status = "ok" if not errors else "invalid"
    return {
        "source_id": source["id"],
        "title": source["title"],
        "kind": source["kind"],
        "tier": source["tier"],
        "url": source["url"],
        "final_url": final_url,
        "retrieved_at": datetime.now(timezone.utc).isoformat(),
        "content_type": content_type,
        "byte_length": len(raw),
        "sha256": digest,
        "supports": source["supports"],
        "identity_check": {"status": status, "errors": errors, "warnings": warnings},
        "text": "" if metadata_only else extracted,
    }


def self_test() -> None:
    manifest = read_json(MANIFEST)
    registry = read_json(REGISTRY)
    validate_configuration(manifest, registry)
    sample = b"<html><style>x</style><body><h1>\xe5\xbc\xa0\xe6\x96\xb0\xe6\xb0\x91</h1><p>\xe8\xb4\xa2\xe5\x8a\xa1\xe6\x8a\xa5\xe8\xa1\xa8\xe5\x88\x86\xe6\x9e\x90</p></body></html>"
    text = HTMLTextExtractor.extract(sample, "text/html; charset=utf-8")
    assert "张新民" in text and "财务报表分析" in text
    assert len({source["id"] for source in manifest["sources"]}) == len(manifest["sources"])
    print(f"self-test ok: {len(manifest['sources'])} sources, allowlist enforced")


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", action="append", default=[], help="collect only this source ID; repeatable")
    parser.add_argument("--output", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--metadata-only", action="store_true", help="omit extracted body text")
    parser.add_argument("--self-test", action="store_true")
    return parser.parse_args()


def main() -> int:
    args = parse_args()
    if args.self_test:
        self_test()
        return 0
    manifest = read_json(MANIFEST)
    registry = read_json(REGISTRY)
    validate_configuration(manifest, registry)
    selected = set(args.source)
    known = {source["id"] for source in manifest["sources"]}
    unknown = selected - known
    if unknown:
        raise SystemExit("unknown source id(s): " + ", ".join(sorted(unknown)))
    sources = [source for source in manifest["sources"] if not selected or source["id"] in selected]
    args.output.parent.mkdir(parents=True, exist_ok=True)
    records = []
    failures = 0
    for source in sources:
        try:
            record = collect(source, args.metadata_only)
        except (OSError, ValueError, urllib.error.URLError) as exc:
            record = {
                "source_id": source["id"],
                "title": source["title"],
                "url": source["url"],
                "retrieved_at": datetime.now(timezone.utc).isoformat(),
                "identity_check": {"status": "fetch_error", "errors": [str(exc)]},
                "text": "",
            }
        if record["identity_check"]["status"] != "ok":
            failures += 1
        records.append(record)
        print(f"{record['source_id']}: {record['identity_check']['status']}")
    with args.output.open("w", encoding="utf-8") as handle:
        for record in records:
            handle.write(json.dumps(record, ensure_ascii=False) + "\n")
    print(f"wrote {len(records)} records to {args.output}; invalid/fetch errors: {failures}")
    return 1 if failures else 0


if __name__ == "__main__":
    raise SystemExit(main())
