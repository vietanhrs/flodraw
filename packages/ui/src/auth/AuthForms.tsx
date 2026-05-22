import { Button } from '@flodesk/grain'
import type { ReactNode, SubmitEvent } from 'react'

import { FieldWrapper } from '../forms/FieldWrapper'
import { AuthNotice, AuthShell } from './AuthShell'

export interface LoginFormValues {
  email: string
  password: string
}

export interface SignupFormValues extends LoginFormValues {
  displayName: string
}

interface LoginScreenProps {
  values: LoginFormValues
  onChange: (values: LoginFormValues) => void
  onSubmit: (values: LoginFormValues) => void
  onGoogle?: () => void
  isSubmitting?: boolean
  error?: ReactNode
  footer?: ReactNode
}

export const LoginScreen = ({
  values,
  onChange,
  onSubmit,
  onGoogle,
  isSubmitting,
  error,
  footer,
}: LoginScreenProps) => {
  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault()
    onSubmit(values)
  }

  return (
    <AuthShell
      title="Sign in"
      subtitle="Welcome back to your workspace."
      footer={footer}
    >
      {error ? <AuthNotice tone="error">{error}</AuthNotice> : null}
      {onGoogle ? (
        <Button variant="neutral" size="l" onClick={onGoogle}>
          Continue with Google
        </Button>
      ) : null}
      <form className="fd-auth__body" onSubmit={submit}>
        <FieldWrapper label="Email address" htmlFor="auth-email">
          <input
            id="auth-email"
            className="fd-input"
            type="email"
            autoComplete="email"
            value={values.email}
            onChange={(event) =>
              onChange({ ...values, email: event.currentTarget.value })
            }
          />
        </FieldWrapper>
        <FieldWrapper label="Password" htmlFor="auth-password">
          <input
            id="auth-password"
            className="fd-input"
            type="password"
            autoComplete="current-password"
            value={values.password}
            onChange={(event) =>
              onChange({ ...values, password: event.currentTarget.value })
            }
          />
        </FieldWrapper>
        <Button
          type="submit"
          variant="accent"
          size="l"
          isDisabled={isSubmitting}
          hasSpinner={isSubmitting}
        >
          Sign in
        </Button>
      </form>
    </AuthShell>
  )
}

interface SignupScreenProps {
  values: SignupFormValues
  onChange: (values: SignupFormValues) => void
  onSubmit: (values: SignupFormValues) => void
  onGoogle?: () => void
  isSubmitting?: boolean
  error?: ReactNode
  inviteNotice?: ReactNode
  footer?: ReactNode
}

export const SignupScreen = ({
  values,
  onChange,
  onSubmit,
  onGoogle,
  isSubmitting,
  error,
  inviteNotice,
  footer,
}: SignupScreenProps) => {
  const submit = (event: SubmitEvent<HTMLFormElement>) => {
    event.preventDefault()
    onSubmit(values)
  }

  return (
    <AuthShell
      title="Create your account"
      subtitle="Start building pages from your workspace."
      footer={footer}
    >
      {inviteNotice ? <AuthNotice>{inviteNotice}</AuthNotice> : null}
      {error ? <AuthNotice tone="error">{error}</AuthNotice> : null}
      {onGoogle ? (
        <Button variant="neutral" size="l" onClick={onGoogle}>
          Continue with Google
        </Button>
      ) : null}
      <form className="fd-auth__body" onSubmit={submit}>
        <FieldWrapper label="Name" htmlFor="signup-name">
          <input
            id="signup-name"
            className="fd-input"
            type="text"
            autoComplete="name"
            value={values.displayName}
            onChange={(event) =>
              onChange({ ...values, displayName: event.currentTarget.value })
            }
          />
        </FieldWrapper>
        <FieldWrapper label="Email address" htmlFor="signup-email">
          <input
            id="signup-email"
            className="fd-input"
            type="email"
            autoComplete="email"
            value={values.email}
            onChange={(event) =>
              onChange({ ...values, email: event.currentTarget.value })
            }
          />
        </FieldWrapper>
        <FieldWrapper label="Password" htmlFor="signup-password">
          <input
            id="signup-password"
            className="fd-input"
            type="password"
            autoComplete="new-password"
            value={values.password}
            onChange={(event) =>
              onChange({ ...values, password: event.currentTarget.value })
            }
          />
        </FieldWrapper>
        <Button
          type="submit"
          variant="accent"
          size="l"
          isDisabled={isSubmitting}
          hasSpinner={isSubmitting}
        >
          Create account
        </Button>
      </form>
    </AuthShell>
  )
}

interface VerificationScreenProps {
  email?: string
  onResend?: () => void
  isResending?: boolean
  error?: ReactNode
  footer?: ReactNode
}

export const EmailVerificationScreen = ({
  email,
  onResend,
  isResending,
  error,
  footer,
}: VerificationScreenProps) => (
  <AuthShell
    title="Check your email"
    footer={footer}
    subtitle={
      email
        ? `We sent a verification link to ${email}.`
        : 'We sent a verification link to your email.'
    }
  >
    {error ? <AuthNotice tone="error">{error}</AuthNotice> : null}
    <AuthNotice>
      Confirm your email address to finish setting up your account.
    </AuthNotice>
    {onResend ? (
      <Button
        variant="neutral"
        size="l"
        onClick={onResend}
        isDisabled={isResending}
        hasSpinner={isResending}
      >
        Resend verification email
      </Button>
    ) : null}
  </AuthShell>
)

interface InviteTokenStateProps {
  title?: string
  message: ReactNode
  action?: ReactNode
}

export const InviteTokenState = ({
  title = 'Invite link unavailable',
  message,
  action,
}: InviteTokenStateProps) => (
  <AuthShell title={title} subtitle="Ask your workspace owner for a new invite.">
    <AuthNotice tone="error">{message}</AuthNotice>
    {action}
  </AuthShell>
)
