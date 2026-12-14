import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type DragEvent,
} from "react";
import {
  Bold,
  Heading2,
  ImagePlus,
  Italic,
  Link2,
  List,
  ListOrdered,
  Quote,
  Redo2,
  RemoveFormatting,
  Trash2,
  Underline,
  Undo2,
  UploadCloud,
} from "lucide-react";
import { Button } from "@/components/ui/button";

export type EditorImage = { url: string; alt: string };

type Props = {
  id: string;
  label: string;
  value: string;
  onChange: (html: string) => void;
  /** Uploads one image and returns the URL the server will serve it from. */
  onUploadImage?: (file: File) => Promise<EditorImage>;
  imageTypes?: string[];
  maxImageBytes?: number;
  maxImages?: number;
  imageHint?: string;
  placeholder?: string;
  disabled?: boolean;
  onError?: (message: string) => void;
};

const defaultTypes = ["image/png", "image/jpeg", "image/gif"];

/** True when the editor holds neither text nor an image. */
export function isRichTextEmpty(html: string) {
  if (/<img\b/i.test(html)) return false;
  const text = html
    .replace(/<[^>]*>/g, "")
    .replace(/&nbsp;/g, " ")
    .trim();
  return text === "";
}

function escapeAttr(value: string) {
  return value
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

/**
 * A small WYSIWYG editor on top of contentEditable. The server still sanitises
 * everything it receives, so the editor only needs to produce reasonable HTML.
 */
export function RichTextEditor({
  id,
  label,
  value,
  onChange,
  onUploadImage,
  imageTypes = defaultTypes,
  maxImageBytes = 2 * 1024 * 1024,
  maxImages = 8,
  imageHint,
  placeholder = "Tulis isi di sini…",
  disabled,
  onError,
}: Props) {
  const editorRef = useRef<HTMLDivElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  const savedRange = useRef<Range | null>(null);
  const [images, setImages] = useState<EditorImage[]>([]);
  const [uploading, setUploading] = useState(0);
  const [dragging, setDragging] = useState(false);
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkUrl, setLinkUrl] = useState("https://");
  const [empty, setEmpty] = useState(true);

  const readImages = useCallback(() => {
    const found = Array.from(
      editorRef.current?.querySelectorAll("img") ?? [],
    ).map((img) => ({
      url: img.getAttribute("src") ?? "",
      alt: img.getAttribute("alt") ?? "",
    }));
    setImages(found);
  }, []);

  // Push external resets (for example clearing the form after publishing) into the DOM.
  useEffect(() => {
    const el = editorRef.current;
    if (el && el.innerHTML !== value) {
      el.innerHTML = value;
      readImages();
    }
    setEmpty(isRichTextEmpty(value));
  }, [value, readImages]);

  useEffect(() => {
    document.execCommand("defaultParagraphSeparator", false, "p");
  }, []);

  function emit() {
    const el = editorRef.current;
    if (!el) return;
    const html = isRichTextEmpty(el.innerHTML) ? "" : el.innerHTML;
    setEmpty(html === "");
    readImages();
    onChange(html);
  }

  function rememberSelection() {
    const selection = window.getSelection();
    if (
      selection &&
      selection.rangeCount &&
      editorRef.current?.contains(selection.anchorNode)
    ) {
      savedRange.current = selection.getRangeAt(0).cloneRange();
    }
  }

  function restoreSelection() {
    const el = editorRef.current;
    if (!el) return;
    el.focus();
    const selection = window.getSelection();
    if (!selection) return;
    selection.removeAllRanges();
    if (savedRange.current) {
      selection.addRange(savedRange.current);
    } else {
      const range = document.createRange();
      range.selectNodeContents(el);
      range.collapse(false);
      selection.addRange(range);
    }
  }

  function run(command: string, arg?: string) {
    restoreSelection();
    document.execCommand(command, false, arg);
    rememberSelection();
    emit();
  }

  function applyLink() {
    const url = linkUrl.trim();
    setLinkOpen(false);
    if (!/^(https?:\/\/|mailto:)/i.test(url)) {
      onError?.("Tautan harus diawali http://, https://, atau mailto:");
      return;
    }
    run("createLink", url);
  }

  async function uploadFiles(files: File[]) {
    if (!onUploadImage || disabled) return;
    for (const file of files) {
      if (!imageTypes.includes(file.type)) {
        onError?.("Gambar harus berformat PNG, JPEG, atau GIF.");
        continue;
      }
      if (file.size > maxImageBytes) {
        onError?.(
          `${file.name}: ukuran melebihi ${Math.round(maxImageBytes / 1024 / 1024)} MB.`,
        );
        continue;
      }
      if (
        (editorRef.current?.querySelectorAll("img").length ?? 0) >= maxImages
      ) {
        onError?.(`Maksimal ${maxImages} gambar per pengumuman.`);
        break;
      }
      setUploading((n) => n + 1);
      try {
        const image = await onUploadImage(file);
        restoreSelection();
        document.execCommand(
          "insertHTML",
          false,
          `<img src="${escapeAttr(image.url)}" alt="${escapeAttr(image.alt)}">`,
        );
        rememberSelection();
        emit();
      } catch (e) {
        onError?.((e as Error).message);
      } finally {
        setUploading((n) => n - 1);
      }
    }
  }

  function removeImage(index: number) {
    const target = editorRef.current?.querySelectorAll("img")[index];
    if (!target) return;
    target.remove();
    emit();
  }

  function onPaste(e: ClipboardEvent<HTMLDivElement>) {
    const files = Array.from(e.clipboardData.files).filter((f) =>
      f.type.startsWith("image/"),
    );
    if (files.length) {
      e.preventDefault();
      void uploadFiles(files);
      return;
    }
    // Keep pasted content clean: plain text only, no Word/web styling.
    const text = e.clipboardData.getData("text/plain");
    if (text) {
      e.preventDefault();
      document.execCommand("insertText", false, text);
      emit();
    }
  }

  function onDrop(e: DragEvent<HTMLElement>) {
    const files = Array.from(e.dataTransfer.files);
    setDragging(false);
    if (files.length) {
      e.preventDefault();
      void uploadFiles(files);
    }
  }

  const tool = (
    label: string,
    icon: React.ReactNode,
    command: string,
    arg?: string,
  ) => (
    <button
      type="button"
      className="rte-tool"
      aria-label={label}
      title={label}
      disabled={disabled}
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => run(command, arg)}
    >
      {icon}
    </button>
  );

  return (
    <div className={`rte${disabled ? " rte-disabled" : ""}`}>
      <div
        className="rte-toolbar"
        role="toolbar"
        aria-label="Alat pemformat teks"
      >
        <div className="rte-group">
          {tool("Tebal", <Bold size={16} />, "bold")}
          {tool("Miring", <Italic size={16} />, "italic")}
          {tool("Garis bawah", <Underline size={16} />, "underline")}
        </div>
        <div className="rte-group">
          {tool("Subjudul", <Heading2 size={16} />, "formatBlock", "h3")}
          {tool("Kutipan", <Quote size={16} />, "formatBlock", "blockquote")}
          {tool("Daftar poin", <List size={16} />, "insertUnorderedList")}
          {tool("Daftar angka", <ListOrdered size={16} />, "insertOrderedList")}
        </div>
        <div className="rte-group">
          <button
            type="button"
            className="rte-tool"
            aria-label="Sisipkan tautan"
            title="Sisipkan tautan"
            aria-expanded={linkOpen}
            disabled={disabled}
            onMouseDown={(e) => {
              e.preventDefault();
              rememberSelection();
            }}
            onClick={() => setLinkOpen((open) => !open)}
          >
            <Link2 size={16} />
          </button>
          {onUploadImage && (
            <button
              type="button"
              className="rte-tool"
              aria-label="Sisipkan gambar"
              title="Sisipkan gambar"
              disabled={disabled}
              onMouseDown={(e) => {
                e.preventDefault();
                rememberSelection();
              }}
              onClick={() => fileRef.current?.click()}
            >
              <ImagePlus size={16} />
            </button>
          )}
          {tool("Hapus format", <RemoveFormatting size={16} />, "removeFormat")}
        </div>
        <div className="rte-group">
          {tool("Urungkan", <Undo2 size={16} />, "undo")}
          {tool("Ulangi", <Redo2 size={16} />, "redo")}
        </div>
      </div>
      {linkOpen && (
        <div className="rte-link">
          <input
            aria-label="Alamat tautan"
            value={linkUrl}
            onChange={(e) => setLinkUrl(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                applyLink();
              }
            }}
            autoFocus
          />
          <Button type="button" size="sm" onClick={applyLink}>
            Pasang tautan
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => setLinkOpen(false)}
          >
            Batal
          </Button>
        </div>
      )}
      <div
        id={id}
        ref={editorRef}
        className="rte-surface"
        role="textbox"
        aria-multiline="true"
        aria-label={label}
        data-empty={empty}
        data-placeholder={placeholder}
        contentEditable={!disabled}
        suppressContentEditableWarning
        onInput={emit}
        onBlur={() => {
          rememberSelection();
          emit();
        }}
        onKeyUp={rememberSelection}
        onMouseUp={rememberSelection}
        onPaste={onPaste}
        onDrop={onDrop}
      />
      {onUploadImage && (
        <section
          className={`rte-upload${dragging ? " rte-upload-active" : ""}`}
          aria-label="Gambar pada pengumuman"
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={onDrop}
        >
          <div className="rte-upload-drop">
            <UploadCloud size={22} aria-hidden="true" />
            <div>
              <strong>Gambar</strong>
              <p>
                Seret gambar ke sini, tempel (Ctrl+V), atau{" "}
                <button
                  type="button"
                  className="link-button"
                  disabled={disabled}
                  onClick={() => fileRef.current?.click()}
                >
                  pilih dari komputer
                </button>
                .
              </p>
              <small>
                {imageHint ??
                  `PNG, JPEG, atau GIF · maks. ${Math.round(maxImageBytes / 1024 / 1024)} MB · hingga ${maxImages} gambar`}
              </small>
            </div>
            <span className="rte-upload-count">
              {images.length}/{maxImages}
            </span>
          </div>
          {uploading > 0 && (
            <p role="status" className="muted small">
              Mengunggah gambar…
            </p>
          )}
          {images.length > 0 && (
            <ul className="rte-images">
              {images.map((image, index) => (
                <li key={`${image.url}-${index}`}>
                  <img src={image.url} alt="" />
                  <span title={image.alt}>
                    {image.alt || `Gambar ${index + 1}`}
                  </span>
                  <button
                    type="button"
                    className="rte-remove"
                    aria-label={`Hapus gambar ${image.alt || index + 1}`}
                    onClick={() => removeImage(index)}
                  >
                    <Trash2 size={14} />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      <input
        id={`${id}-file`}
        ref={fileRef}
        type="file"
        accept={imageTypes.join(",")}
        multiple
        hidden
        data-testid="rte-file"
        onChange={(e) => {
          void uploadFiles(Array.from(e.target.files ?? []));
          e.target.value = "";
        }}
      />
    </div>
  );
}
