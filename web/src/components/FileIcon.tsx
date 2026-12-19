import {
  File,
  FileArchive,
  FileCode,
  FileText,
  FileType,
  Folder,
  Image,
  Music,
  Video,
  type LucideIcon,
} from "lucide-react";

const byKind: Record<string, LucideIcon> = {
  image: Image,
  video: Video,
  audio: Music,
  pdf: FileType,
  text: FileText,
  code: FileCode,
  archive: FileArchive,
};

export function FileKindIcon({ kind, className }: { kind: string; className?: string }) {
  const Icon = byKind[kind] ?? File;
  return <Icon className={className} />;
}

export function FolderIcon({ className }: { className?: string }) {
  return <Folder className={className} />;
}
