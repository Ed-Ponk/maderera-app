import { UserRole } from './auth.models';

export interface UserWarehouseItem {
  id: string;
  code: string;
  name: string;
  is_main: boolean;
}

export interface UserItem {
  id: string;
  email: string;
  full_name: string;
  role_id: UserRole;
  is_active: boolean;
  must_change_password: boolean;
  warehouses: UserWarehouseItem[];
  created_at: string;
}

export interface CreateUserResponse {
  user: {
    id: string;
    email: string;
    full_name: string;
    role_id: UserRole;
    is_active: boolean;
    must_change_password: boolean;
  };
  temporary_password: string;
}
