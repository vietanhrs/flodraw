import type { Team, User } from "@flodraw/contracts";

export type { Team, User };

export type TeamRole = "owner" | "editor" | "viewer";

export interface Category {
  id: string;
  slug: string;
  name: string;
  sortOrder: number;
  isActive: boolean;
}

export interface TemplateSummary {
  id: string;
  categoryId: string;
  slug: string;
  name: string;
  description?: string | null;
  previewHtml?: string | null;
  sortOrder: number;
}

export interface Template extends TemplateSummary {
  initialPageData: Record<string, unknown>;
  initialPageDataVersion: number;
  isActive: boolean;
}

export interface Folder {
  id: string;
  teamId: string;
  name: string;
  createdAt: string;
  updatedAt: string;
}

export interface PageSummary {
  id: string;
  teamId: string;
  folderIds: string[];
  title: string;
  publishedSlug?: string | null;
  publishedUrl?: string | null;
  previewHtml?: string | null;
  updatedAt: string;
  updatedBy: User;
}

export interface Page extends PageSummary {
  pageData: Record<string, unknown>;
  pageDataVersion: number;
  createdAt: string;
  createdBy: User;
}

export interface CreatePagePayload {
  teamId: string;
  title?: string;
  templateId?: string;
  folderIds?: string[];
  pageData?: Record<string, unknown>;
  pageDataVersion?: number;
}

export interface UpdatePagePayload {
  title?: string;
  pageData?: Record<string, unknown>;
  pageDataVersion?: number;
}

export interface PublishPagePayload {
  slug?: string;
  pageData?: Record<string, unknown>;
  previewHtml?: string;
  collaborationUpdate?: string;
}

export interface TeamMember {
  user: User;
  role: TeamRole;
  createdAt: string;
  updatedAt: string;
}

export interface TeamInvite {
  id: string;
  teamId: string;
  email: string;
  role: Exclude<TeamRole, "owner">;
  status: string;
  expiresAt: string;
  acceptedAt?: string | null;
  declinedAt?: string | null;
  cancelledAt?: string | null;
  lastSentAt: string;
  createdAt: string;
  updatedAt: string;
}

export interface IncomingTeamInvite {
  invite: TeamInvite;
  team: Team;
}
