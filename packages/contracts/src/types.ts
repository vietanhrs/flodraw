export interface ApiErrorBody {
  code: string
  message: string
  details?: Record<string, unknown>
}

export interface User {
  id: string
  email: string
  displayName: string
  avatarUrl?: string | null
  isEmailVerified: boolean
  emailVerifiedAt?: string | null
  isAdmin?: boolean
}

export interface Team {
  id: string
  name: string
  ownerUserId: string
  ownerDisplayName?: string
  role: 'owner' | 'editor' | 'viewer'
}

export interface AuthResponse {
  user: User
  teams: Team[]
  isAdmin?: boolean
}

export interface Category {
  id: string
  slug: string
  name: string
  sortOrder: number
  isActive: boolean
}

export interface TemplateSummary {
  id: string
  categoryId: string
  slug: string
  name: string
  description?: string | null
  previewHtml?: string | null
  isActive: boolean
  sortOrder: number
}

export interface Template extends TemplateSummary {
  initialPageData: PageData
  initialPageDataVersion: number
}

export interface PageData {
  backgroundColor?: string
  paddingX?: number
  paddingY?: number
  rows?: unknown[]
}

export interface PublicPage {
  slug: string
  title: string
  pageData: PageData
  pageDataVersion: number
  previewHtml?: string | null
}

export interface LoginPayload {
  email: string
  password: string
}

export interface SignupPayload {
  email: string
  password: string
  displayName: string
  inviteToken?: string
}

export interface UpsertCategoryPayload {
  slug: string
  name: string
  sortOrder?: number
  isActive?: boolean
}

export interface UpsertTemplatePayload {
  categoryId: string
  slug: string
  name: string
  description?: string | null
  initialPageData: PageData
  initialPageDataVersion: number
  previewHtml?: string | null
  sortOrder?: number
  isActive?: boolean
}
