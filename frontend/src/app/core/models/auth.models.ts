export type UserRole = 'dueño' | 'administrativo' | 'ventas' | 'encargado_almacen';

export interface AuthUser {
  id: string;
  email: string;
  fullName: string;
  role: UserRole;
  mustChangePassword: boolean;
  warehouses: string[];
}

export interface LoginResponse {
  access_token: string;
  user: {
    id: string;
    email: string;
    full_name: string;
    role: UserRole;
    must_change_password: boolean;
    warehouses: string[];
  };
}

export interface RefreshResponse {
  access_token: string;
  user: {
    id: string;
    email: string;
    full_name: string;
    role: UserRole;
    must_change_password: boolean;
    warehouses: string[];
  };
}
