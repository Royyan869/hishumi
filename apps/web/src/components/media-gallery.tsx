'use client';

import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { imageIndexesOf, stepImageIndex, viewerIndexFor } from '@/components/media-viewer-nav';

/**
 * Generic media item shape shared by the Post, For Sale, and Auction detail
 * surfaces. All three channels emit an equivalent typed media block, so one
 * gallery serves all detail views.
 */
export interface GalleryMediaItem {
  id?: string;
  type?: string;
  url: string;
  thumbnail_url?: string | null;
}

function FishPlaceholder() {
  return (
    <div className="flex aspect-[4/5] w-full items-center justify-center rounded-container border border-outline-variant bg-surface-variant text-ink-variant">
      <div className="flex flex-col gap-2">
        <svg viewBox="0 0 24 24" width={40} height={40} fill="currentColor" aria-hidden="true">
          <path d="M2.5 12c4-5 9-7.5 13.5-7.5 3 0 5 1.2 5 1.2l-.8 3 1.8 3.3-1.8 3.3.8 3s-2 1.2-5 1.2C11.5 19.5 6.5 17 2.5 12Zm4 0a1.4 1.4 0 1 0 2.8 0 1.4 1.4 0 0 0-2.8 0Z" />
        </svg>
        <span className="text-sm">Foto belum tersedia</span>
      </div>
    </div>
  );
}

/**
 * Canonical detail gallery + fullscreen viewer for Post, For Sale, and
 * Auction (Owner decision: one viewer for all three domains).
 *
 * Photos open via the main image; videos open via the expand control on the
 * video frame (a click on the video itself keeps its play/pause behavior).
 * The viewer shows the shared active index directly — photos as `<img>`,
 * videos as `<video controls>` — and prev/next navigate photos only,
 * skipping video items.
 *
 * Video lifecycle (single active element per media): opening the viewer
 * pauses the gallery video and carries its position into the viewer;
 * closing unmounts the viewer video (playback and audio stop with it) and
 * writes the position back to the gallery element, which stays mounted the
 * whole time. No position is fabricated and no two elements play one media.
 */
export function MediaGallery({ media, title }: { media: GalleryMediaItem[]; title: string }) {
  const items = (media ?? []).filter((item) => Boolean(item?.url));
  const [activeIndex, setActiveIndex] = useState(0);
  const [brokenIndex, setBrokenIndex] = useState<number | null>(null);
  const [viewerOpen, setViewerOpen] = useState(false);
  const [zoom, setZoom] = useState(1);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const closeRef = useRef<HTMLButtonElement | null>(null);
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const wasOpenRef = useRef(false);
  const galleryVideoRef = useRef<HTMLVideoElement | null>(null);
  const viewerVideoRef = useRef<HTMLVideoElement | null>(null);
  const resumeTimeRef = useRef(0);
  const applyResumeRef = useRef(false);

  // Viewer lifecycle: focus the dialog on open, restore the trigger and the
  // gallery video position on close, lock body scroll while open, and attach
  // keyboard controls only while open. Declared before the empty-gallery
  // return so hook order stays stable; the viewer can never open when there
  // are no items. Cleanup releases the scroll lock and the listener on
  // close/unmount — never a double subscription across re-renders.
  useEffect(() => {
    if (!viewerOpen) {
      if (wasOpenRef.current) {
        wasOpenRef.current = false;
        const galleryVideo = galleryVideoRef.current;
        if (galleryVideo && Number.isFinite(resumeTimeRef.current)) {
          try {
            galleryVideo.currentTime = resumeTimeRef.current;
          } catch {
            // Unseekable stream — keep the gallery element untouched.
          }
        }
        triggerRef.current?.focus();
      }
      return;
    }
    wasOpenRef.current = true;
    const originalOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    closeRef.current?.focus();

    function trapTab(event: KeyboardEvent) {
      const dialog = dialogRef.current;
      if (!dialog || event.key !== 'Tab') return;
      const focusables = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusables.length === 0) return;
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.stopPropagation();
        setViewerOpen(false);
      } else if (event.key === 'ArrowRight' || event.key === 'ArrowLeft') {
        event.preventDefault();
        const direction = event.key === 'ArrowRight' ? 1 : -1;
        const indexes = imageIndexesOf(items.map((item) => item.type));
        setActiveIndex((prev) => {
          const safe = Math.min(prev, items.length - 1);
          return stepImageIndex(safe, indexes, direction as 1 | -1);
        });
      } else if (event.key === 'Tab') {
        trapTab(event);
      }
    }

    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      document.body.style.overflow = originalOverflow;
    };
    // `items` identity changes every render (fresh filter); the effect only
    // depends on the open flag — navigation reads the latest list via the
    // functional state update. Gallery and viewer share one activeIndex.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [viewerOpen]);

  if (items.length === 0) {
    return <FishPlaceholder />;
  }

  const safeIndex = Math.min(activeIndex, items.length - 1);
  const current = items[safeIndex];
  const isVideo = current.type === 'video';
  const isBroken = brokenIndex === safeIndex;
  // Prev/next navigation covers photos only — videos are opened from their
  // own frame and are never treated as photos.
  const photoIndexes = imageIndexesOf(items.map((item) => item.type));
  const viewerIndex = viewerIndexFor(safeIndex, items.length);
  const viewerItem = items[viewerIndex];
  const viewerIsVideo = viewerItem?.type === 'video';
  const viewerBroken = brokenIndex === viewerIndex;
  const showViewerNav = photoIndexes.length > 1;
  // A broken photo keeps its inline fallback; everything else is viewable.
  const viewerLabel = viewerIsVideo ? 'Video' : 'Foto';

  function openViewer(trigger: HTMLButtonElement | null) {
    triggerRef.current = trigger;
    if (isVideo) {
      const galleryVideo = galleryVideoRef.current;
      const position = galleryVideo?.currentTime ?? 0;
      galleryVideo?.pause();
      resumeTimeRef.current = Number.isFinite(position) ? position : 0;
      applyResumeRef.current = true;
    } else {
      applyResumeRef.current = false;
    }
    setZoom(1);
    setViewerOpen(true);
  }

  function closeViewer() {
    const viewerVideo = viewerVideoRef.current;
    if (viewerVideo && !viewerVideo.paused) {
      viewerVideo.pause();
    }
    if (viewerVideo && Number.isFinite(viewerVideo.currentTime)) {
      resumeTimeRef.current = viewerVideo.currentTime;
    }
    setZoom(1);
    setViewerOpen(false);
  }

  function stepViewer(direction: 1 | -1) {
    setZoom(1);
    setActiveIndex((prev) => {
      const safe = Math.min(prev, items.length - 1);
      return stepImageIndex(safe, photoIndexes, direction);
    });
  }

  function applyResumeTime(video: HTMLVideoElement | null) {
    viewerVideoRef.current = video;
    if (video && applyResumeRef.current) {
      applyResumeRef.current = false;
      const position = resumeTimeRef.current;
      if (Number.isFinite(position) && position > 0) {
        try {
          video.currentTime = position;
        } catch {
          // Unseekable stream — start from the beginning instead.
        }
      }
    }
  }

  return (
    <div className="flex flex-col gap-3">
      {/* Owner decision: main media fills the fixed 4:5 frame with cover crop
          (landscape and portrait may be cropped, never stretched or
          letterboxed). Container clips via overflow-hidden. */}
      <div className="relative flex aspect-[4/5] w-full items-center justify-center overflow-hidden rounded-container border border-outline-variant bg-surface-variant">
        {isVideo ? (
          <>
            <video
              ref={galleryVideoRef}
              className="h-full w-full object-cover"
              controls
              playsInline
              preload="metadata"
              poster={current.thumbnail_url || undefined}
              src={current.url}
            />
            <button
              type="button"
              ref={triggerRef}
              onClick={(event) => openViewer(event.currentTarget)}
              aria-label={`Buka video ${safeIndex + 1} dari ${items.length} dalam tampilan penuh`}
              className="absolute right-2 top-2 inline-flex h-11 w-11 items-center justify-center rounded-button bg-black/60 text-white transition hover:bg-black/80 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
            >
              <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                <path d="M4 9V4h5v2H6v3H4Zm11-5h5v5h-2V6h-3V4ZM4 15h2v3h3v2H4v-5Zm14 0h2v5h-5v-2h3v-3Z" />
              </svg>
            </button>
          </>
        ) : isBroken ? (
          <div className="flex flex-col items-center gap-2 px-4 text-center text-ink-variant">
            <svg viewBox="0 0 24 24" width={40} height={40} fill="currentColor" aria-hidden="true">
              <path d="M21 5v14H3V5h18Zm-2 2H5v10h14V7Zm-3.5 3.5 2.5 3.5H6l3-4 2 2.5 1.5-2Z" />
            </svg>
            <span className="text-sm">Gambar tidak dapat dimuat</span>
          </div>
        ) : (
          <button
            type="button"
            ref={triggerRef}
            onClick={(event) => openViewer(event.currentTarget)}
            aria-label={`Buka foto ${safeIndex + 1} dari ${items.length} dalam tampilan penuh`}
            className="h-full w-full cursor-zoom-in focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-brand-primary"
          >
            <img
              src={current.url}
              alt={`${title} — foto ${safeIndex + 1} dari ${items.length}`}
              className="h-full w-full object-cover"
              loading="eager"
              decoding="async"
              onError={() => setBrokenIndex(safeIndex)}
            />
          </button>
        )}
      </div>

      {items.length > 1 ? (
        <ul className="flex gap-2 overflow-x-auto pb-1" aria-label="Galeri foto">
          {items.map((item, index) => {
            const selected = index === activeIndex;
            return (
              <li key={item.id || index} className="shrink-0">
                <button
                  type="button"
                  onClick={() => setActiveIndex(index)}
                  aria-label={`Tampilkan media ${index + 1}`}
                  aria-current={selected}
                  className={`flex h-16 w-16 items-center justify-center overflow-hidden rounded-button border bg-surface-variant ${
                    selected
                      ? 'border-brand-primary ring-2 ring-brand-primary/40'
                      : 'border-outline-variant'
                  }`}
                >
                  {item.type === 'video' ? (
                    <svg
                      viewBox="0 0 24 24"
                      width={22}
                      height={22}
                      fill="currentColor"
                      className="text-ink-variant"
                      aria-hidden="true"
                    >
                      <path d="M8 5v14l11-7L8 5Z" />
                    </svg>
                  ) : (
                    <img
                      src={item.thumbnail_url || item.url}
                      alt=""
                      className="h-full w-full object-cover"
                      loading="lazy"
                      decoding="async"
                    />
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      ) : null}

      {viewerOpen && viewerItem
        ? createPortal(
            <div
              className="fixed inset-0 z-[70] flex flex-col bg-black/90"
              onClick={closeViewer}
              aria-hidden={false}
            >
              <div
                ref={dialogRef}
                role="dialog"
                aria-modal="true"
                aria-label={`${title} — ${viewerLabel} ${viewerIndex + 1} dari ${items.length}`}
                className="flex min-h-0 flex-1 flex-col"
                onClick={(event) => event.stopPropagation()}
              >
                <div className="flex items-center justify-between gap-3 p-3 sm:p-4">
                  <p className="truncate text-sm text-white/80">
                    {viewerLabel} {viewerIndex + 1} dari {items.length}
                  </p>
                  <div className="flex shrink-0 items-center gap-2">
                    {!viewerIsVideo && !viewerBroken ? (
                      <>
                        <button
                          type="button"
                          onClick={() => setZoom((value) => Math.max(1, value / 1.5))}
                          disabled={zoom <= 1}
                          aria-label="Perkecil foto"
                          className="inline-flex h-11 w-11 items-center justify-center rounded-button bg-white/10 text-white transition hover:bg-white/20 disabled:opacity-40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
                        >
                          <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                            <path d="M5 11h14v2H5v-2Z" />
                          </svg>
                        </button>
                        <button
                          type="button"
                          onClick={() => setZoom((value) => Math.min(4, value * 1.5))}
                          disabled={zoom >= 4}
                          aria-label="Perbesar foto"
                          className="inline-flex h-11 w-11 items-center justify-center rounded-button bg-white/10 text-white transition hover:bg-white/20 disabled:opacity-40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
                        >
                          <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                            <path d="M11 5h2v6h6v2h-6v6h-2v-6H5v-2h6V5Z" />
                          </svg>
                        </button>
                      </>
                    ) : null}
                    <button
                      type="button"
                      ref={closeRef}
                      onClick={closeViewer}
                      aria-label="Tutup tampilan media"
                      className="inline-flex h-11 w-11 items-center justify-center rounded-button bg-white/10 text-white transition hover:bg-white/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
                    >
                      <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                        <path d="M6.4 5 5 6.4 10.6 12 5 17.6 6.4 19 12 13.4 17.6 19 19 17.6 13.4 12 19 6.4 17.6 5 12 10.6 6.4 5Z" />
                      </svg>
                    </button>
                  </div>
                </div>

                <div className="flex min-h-0 flex-1 items-center justify-center gap-2 px-3 pb-3 sm:gap-4 sm:px-6 sm:pb-6">
                  {showViewerNav ? (
                    <button
                      type="button"
                      onClick={() => stepViewer(-1)}
                      aria-label="Foto sebelumnya"
                      className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-button bg-white/10 text-white transition hover:bg-white/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
                    >
                      <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                        <path d="M15.5 5 8.5 12l7 7 1.8-1.8L12.1 12l5.2-5.2L15.5 5Z" />
                      </svg>
                    </button>
                  ) : null}

                  <div
                    className="flex min-h-0 min-w-0 flex-1 items-center justify-center overflow-auto"
                    style={{ touchAction: zoom > 1 ? 'pan-x pan-y' : 'auto' }}
                  >
                    {viewerIsVideo ? (
                      <video
                        key={viewerItem.url}
                        ref={applyResumeTime}
                        className="max-h-[75vh] w-auto max-w-full"
                        controls
                        playsInline
                        preload="metadata"
                        poster={viewerItem.thumbnail_url || undefined}
                        src={viewerItem.url}
                      />
                    ) : viewerBroken ? (
                      <div className="flex flex-col items-center gap-2 px-4 text-center text-white/80">
                        <svg viewBox="0 0 24 24" width={40} height={40} fill="currentColor" aria-hidden="true">
                          <path d="M21 5v14H3V5h18Zm-2 2H5v10h14V7Zm-3.5 3.5 2.5 3.5H6l3-4 2 2.5 1.5-2Z" />
                        </svg>
                        <span className="text-sm">Gambar tidak dapat dimuat</span>
                      </div>
                    ) : (
                      <img
                        src={viewerItem.url}
                        alt={`${title} — foto ${viewerIndex + 1} dari ${items.length}`}
                        className="max-h-[75vh] w-auto max-w-full object-contain"
                        style={{ transform: zoom > 1 ? `scale(${zoom})` : undefined }}
                        decoding="async"
                        onDoubleClick={() => setZoom((value) => (value > 1 ? 1 : 2))}
                        onError={() => setBrokenIndex(viewerIndex)}
                      />
                    )}
                  </div>

                  {showViewerNav ? (
                    <button
                      type="button"
                      onClick={() => stepViewer(1)}
                      aria-label="Foto berikutnya"
                      className="inline-flex h-11 w-11 shrink-0 items-center justify-center rounded-button bg-white/10 text-white transition hover:bg-white/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white"
                    >
                      <svg viewBox="0 0 24 24" width={20} height={20} fill="currentColor" aria-hidden="true">
                        <path d="m8.5 5 7 7-7 7-1.8-1.8L11.9 12 6.7 6.8 8.5 5Z" />
                      </svg>
                    </button>
                  ) : null}
                </div>
              </div>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}
