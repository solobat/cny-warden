import React, { useEffect, useId, useRef, useState } from "react";
import { FinanceServiceFactory } from "../../services/factory";
import { SearchResult } from "../../services/types";
import { useConfigStore } from "../../store/configStore";
import { useInvestmentStore } from "../../store";
import { LocalBackendClient } from "../../services/localBackend";

interface SecuritySearchProps {
  onSelect: (security: SearchResult) => void;
}

export const SecuritySearch: React.FC<SecuritySearchProps> = ({ onSelect }) => {
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const rootRef = useRef<HTMLDivElement>(null);
  const listboxId = useId();
  const errorId = useId();
  const {
    defaultSource,
    backendEnabled,
    backendBaseUrl,
    backendApiKey,
  } = useConfigStore();
  const { investments } = useInvestmentStore();

  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node))
        setOpen(false);
    };
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, []);

  useEffect(() => {
    const search = async () => {
      if (!query.trim()) {
        setResults([]);
        setOpen(false);
        return;
      }
      setLoading(true);
      setError(null);
      try {
        let nextResults: SearchResult[];
        if (backendEnabled) {
          try {
            nextResults = await new LocalBackendClient({
              baseUrl: backendBaseUrl,
              apiKey: backendApiKey,
            }).search(query.trim());
          } catch {
            nextResults = await FinanceServiceFactory.getInstance(
              defaultSource,
            ).search(query.trim());
          }
        } else {
          nextResults = await FinanceServiceFactory.getInstance(
            defaultSource,
          ).search(query.trim());
        }
        setResults(nextResults);
        setActiveIndex(0);
        setOpen(true);
      } catch (err) {
        console.error("Search failed:", err);
        setError("暂时无法连接行情搜索，请检查数据源后重试。");
      } finally {
        setLoading(false);
      }
    };
    const timeoutId = window.setTimeout(search, 250);
    return () => window.clearTimeout(timeoutId);
  }, [
    query,
    defaultSource,
    backendEnabled,
    backendBaseUrl,
    backendApiKey,
  ]);

  const selectResult = (result: SearchResult) => {
    if (investments.some((investment) => investment.code === result.code)) {
      setError(`${result.name}（${result.code}）已在组合中，可直接修改份额。`);
      return;
    }
    onSelect(result);
    setQuery("");
    setResults([]);
    setOpen(false);
  };

  const handleKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (!open || !results.length) return;
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActiveIndex((index) => (index + 1) % results.length);
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setActiveIndex((index) => (index - 1 + results.length) % results.length);
    } else if (event.key === "Enter") {
      event.preventDefault();
      selectResult(results[activeIndex]);
    } else if (event.key === "Escape") {
      setOpen(false);
    }
  };

  return (
    <div className="security-search" ref={rootRef}>
      <label htmlFor="security-query">标的</label>
      <input
        id="security-query"
        type="search"
        role="combobox"
        aria-expanded={open}
        aria-controls={listboxId}
        aria-autocomplete="list"
        aria-activedescendant={
          open && results[activeIndex]
            ? `${listboxId}-${activeIndex}`
            : undefined
        }
        aria-describedby={error ? errorId : undefined}
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        onKeyDown={handleKeyDown}
        onFocus={() => results.length > 0 && setOpen(true)}
        placeholder="代码或名称"
        autoComplete="off"
      />

      {error && (
        <p id={errorId} className="field-error" role="alert">
          {error}
        </p>
      )}

      {open && (
        <div
          id={listboxId}
          className="search-results"
          role="listbox"
          aria-label="搜索结果"
        >
          {loading ? (
            <p className="search-state" role="status">
              正在检索标的…
            </p>
          ) : results.length === 0 ? (
            <p className="search-state">没有匹配结果，试试完整代码。</p>
          ) : (
            results.map((result, index) => (
              <button
                id={`${listboxId}-${index}`}
                key={`${result.market}-${result.code}`}
                type="button"
                role="option"
                aria-selected={index === activeIndex}
                className={
                  index === activeIndex
                    ? "search-result is-active"
                    : "search-result"
                }
                onMouseEnter={() => setActiveIndex(index)}
                onClick={() => selectResult(result)}
              >
                <span>{result.name}</span>
                <small>
                  {result.code} · {result.market.toUpperCase()}
                </small>
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
};
