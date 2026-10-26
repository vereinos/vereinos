import { Download, FileImage, FileText } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '@vereinos/ui/lib/utils';
import { type Attachment, fileUrl } from '@/lib/api';
import { fileSize } from '@/lib/format';

/**
 * Files of a message: a picture with preview image as the preview (a
 * click opens the original in a new tab), everything else as a card to
 * download. The server only hands out JPEG, PNG and WebP inline.
 */
export function Attachments({ items }: { items: Attachment[] }) {
  if (items.length === 0) return null;
  return (
    <ul className="my-1 flex flex-col gap-1" data-attachments>
      {items.map((a) => (
        <li key={a.id}>{a.image && a.thumbnail ? <Picture attachment={a} /> : <FileCard attachment={a} />}</li>
      ))}
    </ul>
  );
}

/** Tallest a picture is shown, in CSS pixels (as max-h-72). */
const PICTURE_HEIGHT = 288;

/**
 * The size to show a preview image in: its own, at most PICTURE_HEIGHT
 * tall. Known before it loads, so the history keeps the place and does
 * not jump; narrow screens scale it down (max-w-full, h-auto).
 */
function pictureSize(a: Attachment): { width: number; height: number } | undefined {
  const w = a.thumbnail_width;
  const h = a.thumbnail_height;
  if (!w || !h) return undefined;
  const scale = Math.min(1, PICTURE_HEIGHT / h);
  return { width: Math.max(1, Math.round(w * scale)), height: Math.max(1, Math.round(h * scale)) };
}

function Picture({ attachment: a }: { attachment: Attachment }) {
  const { t } = useTranslation();
  const size = pictureSize(a);
  const label = t('files.open', { name: a.name });
  return (
    <a
      href={fileUrl(a.id)}
      target="_blank"
      rel="noopener"
      className="focus-visible:outline-ring block w-fit max-w-full overflow-hidden rounded-medium focus-visible:outline-2 focus-visible:outline-solid"
      aria-label={label}
      title={label}
      data-picture={a.id}
    >
      <img
        src={fileUrl(a.id, true)}
        alt={a.name}
        loading="lazy"
        width={size?.width}
        height={size?.height}
        style={size && { aspectRatio: `${size.width} / ${size.height}` }}
        className={cn(
          'bg-surface-container-highest block max-w-full',
          size ? 'h-auto' : 'max-h-72 object-contain',
        )}
      />
    </a>
  );
}

function FileCard({ attachment: a }: { attachment: Attachment }) {
  const { t, i18n } = useTranslation();
  const Icon = a.image ? FileImage : FileText;
  const size = fileSize(a.size, i18n.language);
  return (
    <a
      href={fileUrl(a.id)}
      download={a.name}
      aria-label={t('files.download', { name: a.name, size })}
      className="border-outline-variant bg-surface-container-low text-on-surface hover:bg-surface-container focus-visible:outline-ring flex min-h-12 max-w-full items-center gap-3 rounded-medium border px-3 py-2 focus-visible:outline-2 focus-visible:outline-solid"
      data-file-card={a.id}
    >
      <Icon aria-hidden="true" className="text-primary size-6 shrink-0" />
      <span className="flex min-w-0 flex-col">
        <span className="text-body-medium truncate">{a.name}</span>
        <span className="text-body-small text-on-surface-variant">{size}</span>
      </span>
      <Download aria-hidden="true" className="text-on-surface-variant ms-auto size-5 shrink-0" />
    </a>
  );
}
