import { request } from '../api';
import type { Usage } from '../usage';

export type Status =
  | 'clarifying' | 'planning' | 'coding' | 'checking' | 'reviewing' | 'merging' | 'done' | 'blocked' | 'cancelled';
export type TaskType = 'feature' | 'bugfix' | 'refactor' | 'test' | 'docs' | 'dependency';
export type RiskLevel = 'L1' | 'L2' | 'L3';
export type DocType = 'prd' | 'td';
export type Stage = DocType | 'code';
export type CaseResult = 'passed' | 'failed' | 'skipped' | '';

export interface Requirement {
  id: number;
  title: string;
  description: string;
  task_type: TaskType;
  risk_level: RiskLevel;
  risk_reason: string;
  status: Status;
  repo_id: number;
  repo: string;
  base_branch: string;
  work_branch: string;
  /** 合并到的分支；旧版本后端不返回 */
  target_branch?: string;
  head_sha: string;
  pushed_sha?: string;
  pr_number: number;
  pr_url: string;
  merge_sha: string;
  created_by: string;
  created_at: string;
  updated_at: string;
}

export interface Message {
  id: number;
  stage: Stage;
  role: 'user' | 'assistant';
  author: string;
  content: string;
  created_at: string;
}

export interface Doc {
  id: number;
  type: DocType;
  version: number;
  content: string;
  questions: string[];
  source: 'ai' | 'user';
  confirmed: boolean;
  created_at: string;
}

export interface TestCase {
  code: string;
  ac_codes: string[];
  title: string;
  priority: 'P0' | 'P1' | 'P2';
  kind: 'auto' | 'manual';
  preconditions: string;
  steps: string[];
  expected: string;
  test_ref: string;
  result: CaseResult;
  note: string;
}

export interface CaseRun {
  result: Exclude<CaseResult, ''>;
  note: string;
  commit_sha: string;
  author: string; // 为空表示由平台自动执行
  created_at: string;
}

/** 仓库中某个需求的用例。 */
export interface RepoCase {
  requirement_id: number;
  requirement_title: string;
  requirement_status: Status;
  case: TestCase;
  runs: CaseRun[]; // 最近 10 次执行，新的在前
}

export interface CheckRun {
  id: number;
  job_id: number;
  kind: 'format' | 'build' | 'lint' | 'test' | 'scan' | 'cases';
  round: number;
  is_baseline: boolean;
  command: string;
  commit_sha: string;
  passed: boolean;
  output: string;
  duration_ms: number;
  created_at: string;
}

export interface StatusEvent {
  status: Status;
  created_at: string;
}

export interface Job {
  id?: number; // 旧版本后端不返回
  type: string;
  status: 'queued' | 'running' | 'succeeded' | 'failed';
  error: string;
  /** 由用户暂停，状态为 failed；旧版本后端不返回 */
  paused?: boolean;
  progress: string;
  phases?: string[]; // 依次经过的阶段，最后一个是当前阶段
  round: number; // 自动修复轮次
  started_at: string;
  phase_started_at: string;
}

export interface Finding {
  severity: 'blocker' | 'suggestion';
  file: string;
  line: number;
  title: string;
  detail: string;
}

export interface Review {
  commit_sha: string;
  summary: string;
  findings: Finding[];
  /** 最近一次人工发言之后，自动修改的轮数；旧版本后端不返回 */
  auto_fixes?: number;
  created_at: string;
}

export interface Estimate {
  samples: number; // 参考的以往执行次数
  min_ms: number;
  max_ms: number;
  limit_ms: number; // 单次 AI 执行的最长时间
}

export interface JobRun {
  id: number;
  type: string;
  status: Job['status'];
  error: string;
  started_at: string;
  finished_at: string;
  event_count: number;
}

export interface JobEvent {
  id: number;
  content: string;
  created_at: string;
}

export interface Diff {
  files: { path: string; additions: number; deletions: number }[];
  patch: string;
  truncated: boolean;
}

export interface Detail {
  requirement: Requirement;
  messages: Message[];
  documents: Doc[];
  test_cases: TestCase[];
  timeline: StatusEvent[];
  usage: Usage[];
  check_runs: CheckRun[];
  events: JobEvent[];
  review?: Review | null;
  /** 尚未提交的文件数 */
  uncommitted?: number;
  /** 工作分支上有已提交的改动；旧版本后端不返回 */
  has_code?: boolean;
  estimate?: Estimate | null;
  job: Job | null;
}

export interface NewRequirement {
  title: string;
  description: string;
  task_type: TaskType;
  risk_level: RiskLevel;
  repo_id: number;
  base_branch: string;
  work_branch?: string;
}

export const statusView: Record<Status, { label: string; color: string }> = {
  clarifying: { label: '需求澄清', color: 'processing' },
  planning: { label: '技术方案', color: 'processing' },
  coding: { label: '编码', color: 'processing' },
  checking: { label: '检查中', color: 'processing' },
  reviewing: { label: '待评审', color: 'warning' },
  merging: { label: '合并中', color: 'processing' },
  done: { label: '已完成', color: 'success' },
  blocked: { label: '受阻', color: 'error' },
  cancelled: { label: '已取消', color: 'default' },
};

export const taskTypes: Record<TaskType, { label: string; risk: RiskLevel }> = {
  feature: { label: '新功能', risk: 'L2' },
  bugfix: { label: '修复缺陷', risk: 'L1' },
  refactor: { label: '重构', risk: 'L2' },
  test: { label: '补充测试', risk: 'L1' },
  docs: { label: '更新文档', risk: 'L1' },
  dependency: { label: '依赖升级', risk: 'L2' },
};

const path = (id: number, action = '') => `/requirements/${id}${action}`;
export const listRequirements = () => request<{ items: Requirement[] }>('GET', '/requirements').then((r) => r.items);
export const getRequirement = (id: number) => request<Detail>('GET', path(id));
export const createRequirement = (v: NewRequirement) => request<Requirement>('POST', '/requirements', v);
export const sendMessage = (id: number, content: string) => request<null>('POST', path(id, '/messages'), { content });
export const saveDocument = (id: number, base_id: number, content: string) =>
  request<null>('POST', path(id, '/documents'), { base_id, content });
export const approve = (id: number, document_id: number) => request<null>('POST', path(id, '/approvals'), { document_id });
export const act = (id: number, action: 'reopen' | 'retry' | 'cancel' | 'push' | 'pause') => request<null>('POST', path(id, `/${action}`));
export const getDiff = (id: number) => request<Diff>('GET', path(id, '/diff'));
export const markCase = (id: number, code: string, result: CaseResult, note = '') =>
  request<null>('POST', path(id, `/test-cases/${code}/runs`), { result, note });
export const listRepoCases = async (repoId: number) =>
  (await request<{ items: RepoCase[] }>('GET', `/repos/${repoId}/test-cases`)).items;
export const listJobs = async (id: number) => (await request<{ items: JobRun[] }>('GET', path(id, '/jobs'))).items;
export const getJobEvents = async (id: number, jobId: number) =>
  (await request<{ items: JobEvent[] }>('GET', path(id, `/jobs/${jobId}/events`))).items;
export const approveReview = (id: number, commit_sha: string, accept_risk: boolean, target_branch: string) =>
  request<null>('POST', path(id, '/review-approval'), { commit_sha, accept_risk, target_branch });
export const approveMerge = (id: number, commit_sha: string, target_branch: string) =>
  request<null>('POST', path(id, '/merge'), { commit_sha, target_branch });
/** 更换已提交的 PR 的目标分支。 */
export const setTarget = (id: number, target_branch: string) => request<null>('PUT', path(id, '/target'), { target_branch });
