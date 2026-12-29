export type FeatureState = {
  active: boolean;
  state: string;
  reason: string;
};

export type Health = {
  status: "ok" | "degraded" | string;
  features: Record<string, FeatureState | undefined>;
};

export type FileType = "file" | "directory" | "symlink";

export type FileEntry = {
  name: string;
  path: string;
  type: FileType;
  size?: number;
  mtime?: string;
  symlinkTarget?: string;
  broken?: boolean;
  external?: boolean;
};

export type FileList = {
  path: string;
  entries: FileEntry[];
};

export type FileStat = {
  path: string;
  type: FileType;
  size?: number;
  mtime?: string;
  symlinkTarget?: string;
  broken?: boolean;
  external?: boolean;
};

export type FileContent = {
  path: string;
  size: number;
  mtime: string;
  content: string;
};

export type SaveResult = {
  path: string;
  size: number;
  mtime: string;
};

export type UploadResult = SaveResult;

export type SymlinkResult = {
  path: string;
  target: string;
};

export type PreviewResponse = {
  url: string;
};

export type ExtensionScope = {
  children: boolean;
};

export type ExtensionParamStatus = {
  name: string;
  type?: string;
  required?: boolean;
  hasDefault?: boolean;
  default?: unknown;
  description?: string;
  hasValue?: boolean;
  value?: unknown;
  hasEffective?: boolean;
  effective?: unknown;
};

export type ExtensionRevision = {
  sourceKind?: string;
  source?: string;
  location?: string;
  pin?: string;
  contentHash?: string;
  installedAt?: string;
  committedAt?: string;
};

export type ExtensionStatus = {
  path: string;
  name?: string;
  description?: string;
  type?: string;
  version?: string;
  apiVersion?: number;
  permissions?: string[];
  events?: string[];
  scope?: ExtensionScope | string;
  enabled?: boolean;
  trusted?: boolean;
  httpAllowlist?: string[];
  params?: ExtensionParamStatus[] | Record<string, unknown>;
  revision?: ExtensionRevision | number;
  error?: string;
};

export type CatalogEntry = {
  path: string;
  name?: string;
  description?: string;
  type?: string;
  version?: string;
  apiVersion?: number;
  error?: string;
};

export type ExtensionSourceKind = "local" | "native" | "community";

export type ExtensionPatch = {
  enabled?: boolean;
  trusted?: boolean;
  allowlist?: string[];
  params?: Record<string, unknown>;
};

export type ExtensionInstallRequest = {
  path: string;
  sourceKind: ExtensionSourceKind;
  location: string;
  pin: string;
};
