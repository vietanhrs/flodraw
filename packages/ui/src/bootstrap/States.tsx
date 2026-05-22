import { Button, Spinner, Text } from "@flodesk/grain";

type StateVariant = "empty" | "error" | "loading";

interface BaseStateProps {
  title: string;
  body?: string;
  actionLabel?: string;
  onAction?: () => void;
  variant?: StateVariant;
}

export const EmptyState = ({
  title,
  body,
  actionLabel,
  onAction,
  variant = "empty",
}: BaseStateProps) => (
  <section className={`fd-state fd-state--${variant}`} aria-live="polite">
    <div className="fd-state__inner">
      {variant === "loading" ? (
        <div className="fd-state__loading-row">
          <Spinner />
          <h2 className="fd-state__title">{title}</h2>
        </div>
      ) : (
        <h2 className="fd-state__title">{title}</h2>
      )}
      {body ? <p className="fd-state__body">{body}</p> : null}
      {actionLabel && onAction ? (
        <div className="fd-state__action">
          <Button variant="accent" size="m" onClick={onAction}>
            {actionLabel}
          </Button>
        </div>
      ) : null}
    </div>
  </section>
);

export const LoadingState = ({ title = "Loading" }: { title?: string }) => (
  <EmptyState title={title} variant="loading" />
);

export const ErrorState = ({
  title = "Unable to load",
  body,
  actionLabel,
  onAction,
}: Omit<BaseStateProps, "variant" | "title"> & { title?: string }) => (
  <EmptyState
    title={title}
    body={body}
    actionLabel={actionLabel}
    onAction={onAction}
    variant="error"
  />
);

export const InlineErrorMessage = ({
  children,
}: {
  children: React.ReactNode;
}) => (
  <Text tag="p" size="s" color="content2">
    {children}
  </Text>
);
