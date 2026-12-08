/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useQueryClient } from '@tanstack/react-query'
import {
  createFileRoute,
  useNavigate,
  useParams,
  useSearch,
} from '@tanstack/react-router'
import i18next from 'i18next'
import { useEffect, useRef } from 'react'
import { toast } from 'sonner'

import { OAuthCallbackScreen } from '@/features/auth/components/oauth-callback-screen'
import {
  OAUTH_POPUP_CALLBACK_MESSAGE,
  OAUTH_POPUP_RESULT_MESSAGE,
} from '@/features/auth/constants'
import { useAuthRedirect } from '@/features/auth/hooks/use-auth-redirect'
import { sanitizeAuthRedirect } from '@/features/auth/lib/auth-redirect'
import {
  parseTelegramBindCallback,
  postTelegramBindResult,
  startOAuthBindResponseDeadline,
} from '@/features/auth/lib/oauth-bind-window'
import {
  clearOAuthPopupMarker,
  consumeOAuthLoginRedirect,
  getOAuthSessionStorage,
  readOAuthPopupMarker,
  resolveOAuthCallbackMode,
} from '@/features/auth/lib/oauth-callback-mode'
import type { LoginResponse } from '@/features/auth/types'
import { api, type ApiRequestConfig } from '@/lib/api'
import { publishAccountBindingEvent } from '@/lib/auth-session-sync'
import { handleServerError } from '@/lib/handle-server-error'
import { AuthOperationError } from '@/lib/secure-verification'
import { getServerErrorMessageKey } from '@/lib/server-error-message'
import { useAuthStore } from '@/stores/auth-store'

interface OAuthBindResult {
  action: 'bind'
  notification_warning?: boolean
}

type OAuthCallbackResponse = Omit<LoginResponse, 'data'> & {
  data?: LoginResponse['data'] | OAuthBindResult
  message_key?: string
  message_params?: Record<string, unknown>
}

function isOAuthBindResult(value: unknown): value is OAuthBindResult {
  return (
    Boolean(value) &&
    typeof value === 'object' &&
    (value as { action?: unknown }).action === 'bind'
  )
}

interface OAuthPopupResult {
  intent: 'bind' | 'verify'
  type: typeof OAUTH_POPUP_RESULT_MESSAGE
  provider: string
  state: string
  success: boolean
  message?: string
}

function OAuthCallback() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const { handleLoginResult } = useAuthRedirect()
  const loginExchange = useRef<{
    key: string
    request: Promise<{ data: OAuthCallbackResponse }>
  } | null>(null)
  const completedLogin = useRef<string | null>(null)
  const { provider } = useParams({ from: '/oauth/$provider' }) as {
    provider: string
  }
  const search = useSearch({ from: '/oauth/$provider' }) as {
    code?: string
    state?: string
    error?: string
    error_description?: string
    redirect?: string
    telegram_bind?: string
    flow_token?: string
    error_code?: string
  }
  const callbackState = search.state ?? ''
  const isTelegramBindCallback =
    provider === 'telegram' &&
    (search.telegram_bind === 'success' || search.telegram_bind === 'error')
  const storage =
    typeof window !== 'undefined' ? getOAuthSessionStorage(window) : null
  const popupIntent = isTelegramBindCallback
    ? null
    : readOAuthPopupMarker(provider, callbackState, storage)
  let mode: 'login' | 'bind' | 'verify' = 'login'
  if (isTelegramBindCallback) {
    mode = 'bind'
  } else if (typeof window !== 'undefined') {
    mode = resolveOAuthCallbackMode(provider, callbackState, {
      opener: window.opener,
      storage,
    })
  }
  const screenMode = mode !== 'login' ? mode : (popupIntent ?? 'login')

  useEffect(() => {
    if (typeof window === 'undefined') return

    const code = search.code ?? ''
    const state = callbackState
    const telegramCallback =
      provider === 'telegram'
        ? parseTelegramBindCallback({
            telegram_bind: search.telegram_bind,
            flow_token: search.flow_token,
            error_code: search.error_code,
          })
        : null
    if (telegramCallback) {
      const opener = window.opener
      if (
        !postTelegramBindResult(
          telegramCallback,
          opener,
          window.location.origin
        )
      ) {
        toast.error(i18next.t('Telegram binding failed. Please try again.'))
        const closeTimeout = window.setTimeout(() => window.close(), 1500)
        return () => window.clearTimeout(closeTimeout)
      }
      window.close()
      return
    }

    if (mode === 'bind' || mode === 'verify') {
      const opener = window.opener
      if (!opener || opener.closed) {
        toast.error(i18next.t('OAuth window is no longer available.'))
        return
      }

      let cancelResultTimeout: () => void = () => undefined
      let delayedClose: number | undefined
      const handleBindingResult = (event: MessageEvent<unknown>) => {
        if (
          event.origin !== window.location.origin ||
          event.source !== opener
        ) {
          return
        }
        const result = event.data as Partial<OAuthPopupResult> | null
        if (
          !result ||
          result.type !== OAUTH_POPUP_RESULT_MESSAGE ||
          result.intent !== mode ||
          result.provider !== provider ||
          result.state !== state
        ) {
          return
        }
        cancelResultTimeout()
        if (result.success) {
          if (mode === 'bind') toast.success(i18next.t('Binding successful!'))
          window.close()
          return
        }
        handleServerError(result, i18next.t('OAuth failed'))
        delayedClose = window.setTimeout(() => window.close(), 1500)
      }

      window.addEventListener('message', handleBindingResult)
      cancelResultTimeout = startOAuthBindResponseDeadline(() => {
        toast.error(
          i18next.t('OAuth authorization timed out. Please try again.')
        )
        delayedClose = window.setTimeout(() => window.close(), 1500)
      })
      opener.postMessage(
        {
          type: OAUTH_POPUP_CALLBACK_MESSAGE,
          intent: mode,
          provider,
          code,
          state,
          error: search.error,
          errorDescription: search.error_description,
        },
        window.location.origin
      )
      return () => {
        window.removeEventListener('message', handleBindingResult)
        cancelResultTimeout()
        if (delayedClose !== undefined) window.clearTimeout(delayedClose)
      }
    }

    if (popupIntent === 'verify') {
      clearOAuthPopupMarker(storage, provider)
      toast.error(i18next.t('OAuth window is no longer available.'))
      return
    }

    const safeNavigate = (target: unknown, fallback = '/dashboard') => {
      const href =
        sanitizeAuthRedirect(target, window.location.origin) ?? fallback
      void navigate({ href, replace: true })
    }

    const isDirectBind = popupIntent === 'bind'
    const failureFallback = isDirectBind ? '/security' : '/sign-in'

    if (!code && !search.error) {
      clearOAuthPopupMarker(storage, provider)
      toast.error(i18next.t('Missing code'))
      safeNavigate(failureFallback, failureFallback)
      return
    }

    const loginKey = `${provider}:${state}:${code}`
    if (completedLogin.current === loginKey) return
    let active = true
    void (async () => {
      try {
        const config: ApiRequestConfig = {
          params: {
            code: code || undefined,
            state,
            error: search.error,
            error_description: search.error_description,
          },
          skipBusinessError: true,
          skipAuthRefresh: true,
          ...(isDirectBind
            ? {
                skipErrorHandler: true,
                singleUseAuthorization: true,
                disableDuplicate: true,
              }
            : {}),
        }
        if (loginExchange.current?.key !== loginKey) {
          loginExchange.current = {
            key: loginKey,
            request: api.get<OAuthCallbackResponse>(
              `/api/oauth/${provider}`,
              config
            ),
          }
        }
        const response = await loginExchange.current.request
        if (!active) return
        if (response.data?.success) {
          completedLogin.current = loginKey
          if (isOAuthBindResult(response.data.data)) {
            clearOAuthPopupMarker(storage, provider)
            const currentUserId = useAuthStore.getState().auth.user?.id
            if (currentUserId) {
              publishAccountBindingEvent(provider, currentUserId)
            }
            void queryClient.invalidateQueries({ queryKey: ['user-bonuses'] })
            toast.success(i18next.t('Binding successful!'))
            if (response.data.data.notification_warning) {
              toast.warning(
                i18next.t(
                  'The change succeeded, but the notification email could not be sent.'
                )
              )
            }
            safeNavigate('/security', '/security')
            return
          }
          if (
            await handleLoginResult(
              response.data.data,
              search.redirect ?? consumeOAuthLoginRedirect(state) ?? undefined
            )
          ) {
            toast.success(i18next.t('Signed in successfully!'))
          }
          return
        }
        clearOAuthPopupMarker(storage, provider)
        const messageKey = getServerErrorMessageKey(response.data)
        handleServerError(
          response.data,
          messageKey
            ? i18next.t(messageKey)
            : response.data?.message || i18next.t('OAuth failed')
        )
      } catch (error: unknown) {
        if (!active) return
        clearOAuthPopupMarker(storage, provider)
        handleServerError(
          AuthOperationError.from(error, i18next.t('OAuth failed'))
        )
      }
      safeNavigate(failureFallback, failureFallback)
    })()
    return () => {
      active = false
    }
  }, [
    callbackState,
    mode,
    navigate,
    handleLoginResult,
    popupIntent,
    provider,
    queryClient,
    search.code,
    search.error,
    search.error_code,
    search.error_description,
    search.flow_token,
    search.redirect,
    search.telegram_bind,
    storage,
  ])

  return <OAuthCallbackScreen provider={provider} mode={screenMode} />
}

export const Route = createFileRoute('/oauth/$provider')({
  component: OAuthCallback,
})
