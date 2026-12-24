import { request } from '../api';
import type { Usage } from '../usage';

export interface KnowledgeDoc {
  id: number; // 0 表示尚未生成
  topic: string;
  title: string;
  version: number;
  content: string;
  sources: string[];
  branch: string;
  commit_sha: string;
  source: 'ai' | 'user' | '';
  created_at: string;
}

export interface Knowledge {
  items: KnowledgeDoc[];
  branch: string;
  current_sha: string;
  usage: Usage[];
  job: { status: 'queued' | 'running' | 'succeeded' | 'failed'; error: string; progress: string } | null;
}

export const getKnowledge = (repoId: number) => request<Knowledge>('GET', `/repos/${repoId}/knowledge`);
export const generateKnowledge = (repoId: number) => request<null>('POST', `/repos/${repoId}/knowledge/generate`);
export const cancelKnowledge = (repoId: number) => request<null>('POST', `/repos/${repoId}/knowledge/cancel`);
export const saveKnowledge = (repoId: number, topic: string, base_id: number, content: string) =>
  request<null>('PUT', `/repos/${repoId}/knowledge/${topic}`, { base_id, content });
