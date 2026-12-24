import { request } from '../api';

export type RepoKind = 'frontend' | 'backend' | 'fullstack';
export type CloneStatus = 'pending' | 'cloning' | 'ready' | 'empty' | 'failed';

export interface Commands {
  format_cmd: string;
  build_cmd: string;
  lint_cmd: string;
  test_cmd: string;
  scan_cmd: string;
}

export interface RepoSettings extends Commands {
  kind: RepoKind;
  risk_rules: string[];
  commit_docs: boolean;
}

export interface Repo extends RepoSettings {
  id: number;
  git_url: string;
  canonical_url: string;
  default_branch: string;
  current_branch: string;
  local_path: string;
  clone_status: CloneStatus;
  clone_error: string;
  suggested: Commands;
  created_at: string;
  updated_at: string;
}

export const kindLabels: Record<RepoKind, string> = { frontend: '前端', backend: '后端', fullstack: '全栈' };
export const kindOptions = Object.entries(kindLabels).map(([value, label]) => ({ value, label }));

export const listRepos = () => request<{ items: Repo[] }>('GET', '/repos').then((r) => r.items);
export const createRepo = (v: { git_url: string; kind: RepoKind }) => request<Repo>('POST', '/repos', v);
export const updateRepo = (id: number, v: RepoSettings) => request<Repo>('PUT', `/repos/${id}`, v);
export const cloneRepo = (id: number) => request<Repo>('POST', `/repos/${id}/clone`);
export const listBranches = (id: number) =>
  request<{ current: string; default: string; items: string[] }>('GET', `/repos/${id}/branches`);
/** 传入 from 时，从该分支新建 branch，推送到远程后再切换。 */
export const switchBranch = (id: number, branch: string, from?: string) =>
  request<Repo>('PUT', `/repos/${id}/branch`, { branch, from });
