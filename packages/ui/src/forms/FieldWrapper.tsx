import type { ReactNode } from "react";

interface FieldWrapperProps {
  label: string;
  htmlFor?: string;
  hint?: ReactNode;
  error?: ReactNode;
  children: ReactNode;
}

export const FieldWrapper = ({
  label,
  htmlFor,
  hint,
  error,
  children,
}: FieldWrapperProps) => (
  <div className="fd-field">
    <label className="fd-field__label" htmlFor={htmlFor}>
      {label}
    </label>
    {children}
    {hint ? <p className="fd-field__hint">{hint}</p> : null}
    {error ? (
      <p className="fd-field__error" role="alert">
        {error}
      </p>
    ) : null}
  </div>
);
