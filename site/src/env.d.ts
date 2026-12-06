interface ImportMetaEnv {
  readonly VITE_RELAY_URL?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

interface Window {
  readonly TTYBEAM_RELAY?: string;
}
