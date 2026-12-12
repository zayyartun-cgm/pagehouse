import { useQuery } from "@tanstack/react-query";
import DOMPurify from "dompurify";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { api } from "../api/client";

const FONT_SIZES = [14, 16, 18, 20, 22, 24];
const FONT_KEY = "reader.fontSize";

function readFontSize() {
  try {
    return Number(localStorage.getItem(FONT_KEY)) || 18;
  } catch {
    return 18;
  }
}

export default function ReaderPage() {
  const params = useParams();
  const novelId = Number(params.novelId);
  const index = Number(params.index);
  const navigate = useNavigate();
  const [fontSize, setFontSize] = useState(readFontSize);

  const { data: chapter, isLoading, error } = useQuery({
    queryKey: ["novels", novelId, "chapters", index],
    queryFn: () => api.chapter(novelId, index),
  });

  // The backend already sanitizes; this is defense in depth.
  const html = useMemo(() => (chapter ? DOMPurify.sanitize(chapter.content_html) : ""), [chapter]);

  useEffect(() => {
    try {
      localStorage.setItem(FONT_KEY, String(fontSize));
    } catch {
      /* storage unavailable */
    }
  }, [fontSize]);

  useEffect(() => {
    window.scrollTo(0, 0);
  }, [index]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!chapter) return;
      if (e.key === "ArrowLeft" && chapter.prev_index)
        navigate(`/novels/${novelId}/chapters/${chapter.prev_index}`);
      if (e.key === "ArrowRight" && chapter.next_index)
        navigate(`/novels/${novelId}/chapters/${chapter.next_index}`);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [chapter, navigate, novelId]);

  const step = (dir: 1 | -1) => {
    const i = FONT_SIZES.indexOf(fontSize) + dir;
    if (i >= 0 && i < FONT_SIZES.length) setFontSize(FONT_SIZES[i]);
  };

  const nav = chapter && (
    <div className="flex justify-between text-sm">
      {chapter.prev_index ? (
        <Link to={`/novels/${novelId}/chapters/${chapter.prev_index}`} className="hover:underline">
          ← Previous
        </Link>
      ) : (
        <span />
      )}
      {chapter.next_index ? (
        <Link to={`/novels/${novelId}/chapters/${chapter.next_index}`} className="hover:underline">
          Next →
        </Link>
      ) : (
        <span />
      )}
    </div>
  );

  return (
    <div className="mx-auto max-w-2xl px-4 py-6">
      <div className="mb-6 flex items-center justify-between text-sm">
        <Link to={`/novels/${novelId}`} className="truncate text-stone-500 hover:underline">
          ← {chapter?.novel_title ?? "Back"}
        </Link>
        <div className="flex items-center gap-1">
          <button onClick={() => step(-1)} className="rounded px-2 py-1 hover:bg-stone-200 dark:hover:bg-stone-800">
            A−
          </button>
          <button onClick={() => step(1)} className="rounded px-2 py-1 hover:bg-stone-200 dark:hover:bg-stone-800">
            A+
          </button>
        </div>
      </div>

      {isLoading && <p className="text-sm text-stone-500">Loading…</p>}
      {error && <p className="text-sm text-rose-600">{error.message}</p>}

      {chapter && (
        <article className="space-y-6">
          {nav}
          <h1 className="text-2xl font-semibold">{chapter.title}</h1>
          <div
            className="chapter-body font-serif leading-relaxed"
            style={{ fontSize }}
            dangerouslySetInnerHTML={{ __html: html }}
          />
          {nav}
        </article>
      )}
    </div>
  );
}
