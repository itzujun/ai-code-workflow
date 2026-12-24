import { request } from '../api';
import type { User } from '../users/api';

export interface AuthStatus {
  initialized: boolean;
  user: User | null;
}

export const getAuthStatus = () => request<AuthStatus>('GET', '/auth/status');
export const login = (v: { username: string; password: string }) => request<User>('POST', '/auth/login', v);
export const setup = (v: { username: string; display_name: string; password: string }) =>
  request<User>('POST', '/auth/setup', v);
export const logout = () => request<null>('POST', '/auth/logout');
export const changePassword = (v: { old_password: string; new_password: string }) =>
  request<null>('PUT', '/auth/password', v);
