import { useState } from 'react'

import {
  authService,
  errorMessageForCode,
  toApiError,
  useSessionStore,
} from '@flodraw/contracts'
import { LoginScreen, type LoginFormValues } from '@flodraw/ui'
import { useSWRConfig } from 'swr'
import { Navigate, useNavigate } from 'react-router-dom'

export const LoginPage = () => {
  const navigate = useNavigate()
  const { mutate } = useSWRConfig()
  const setSession = useSessionStore((state) => state.setSession)
  const existingUser = useSessionStore((state) => state.user)
  const [values, setValues] = useState<LoginFormValues>({
    email: '',
    password: '',
  })
  const [error, setError] = useState('')
  const [isSubmitting, setSubmitting] = useState(false)

  if (existingUser) return <Navigate to="/pages" replace />

  const submit = async (payload: LoginFormValues) => {
    setError('')
    setSubmitting(true)
    try {
      const result = await authService().login(payload)
      setSession({ ...result.user, isAdmin: result.isAdmin }, result.teams)
      await mutate('session.me', result, { revalidate: false })
      navigate('/pages', { replace: true })
    } catch (err) {
      const apiError = toApiError(err)
      setError(errorMessageForCode(apiError.code))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <LoginScreen
      values={values}
      onChange={setValues}
      onSubmit={(nextValues) => {
        void submit(nextValues)
      }}
      isSubmitting={isSubmitting}
      error={error}
    />
  )
}
