import { request } from '../api';

export type Role = 'admin' | 'member';

export interface User {
  id: number;
  username: string;
  display_name: string;
  role: Role;
  disabled: boolean;
  created_at: string;
}

export const roleLabels: Record<Role, string> = { admin: '管理员', member: '成员' };
export const roleOptions = Object.entries(roleLabels).map(([value, label]) => ({ value, label }));

// 与后端规则一致：bcrypt 最多处理 72 字节。
export const passwordRules = [
  { required: true, message: '请填写密码' },
  {
    validator: async (_: unknown, value?: string) => {
      const size = new TextEncoder().encode(value ?? '').length;
      if (value && (size < 8 || size > 72)) throw new Error('密码长度须为 8 到 72 个字节');
    },
  },
];

export const listUsers = () => request<{ items: User[] }>('GET', '/users').then((r) => r.items);
export const createUser = (v: { username: string; display_name: string; password: string; role: Role }) =>
  request<User>('POST', '/users', v);
export const updateUser = (id: number, v: Pick<User, 'display_name' | 'role' | 'disabled'>) =>
  request<User>('PUT', `/users/${id}`, v);
export const resetPassword = (id: number, password: string) =>
  request<null>('POST', `/users/${id}/password`, { password });
