export type Tone = "neutral" | "info" | "success" | "warning" | "danger";

export interface FieldProps {
  id?: string;
  label: string;
  hideLabel?: boolean;
  help?: string;
  hint?: string;
  error?: string;
  required?: boolean;
}

export interface Choice {
  label: string;
  value: string;
  disabled?: boolean;
}

export interface ToastMessage {
  id: string;
  message: string;
  tone?: Tone;
  duration?: number;
}

export interface TableColumn<Row> {
  key: string;
  label: string;
  /** Used for rendering, filtering and sorting. Defaults to row[key]. */
  value?: (row: Row) => string | number | undefined;
  sortable?: boolean;
  hideLabel?: boolean;
  align?: "start" | "end";
}

export interface PageRequest {
  page: number;
  pageSize: number;
}
