/**
 * Aturan hak akses sisi frontend. Backend tetap menjadi pemeriksa utama;
 * helper ini hanya menyembunyikan menu/halaman yang tidak diizinkan.
 */
export type AccessContext = {
  isAdmin: boolean;
  all: boolean;
  permissions: string[];
  menus: string[];
};

export interface AccessAware {
  access: AccessContext | null;
}

export const EMPTY_ACCESS: AccessContext = {
  isAdmin: false,
  all: false,
  permissions: [],
  menus: [],
};

/** Identifier menu "laporan/arsip" → kunci izin "menu.laporan.arsip". */
export const menuPermissionName = (ident: string): string => {
  const clean = ident.replace(/^\/+|\/+$/g, '').replace(/\//g, '.').toLowerCase();
  return clean ? `menu.${clean}` : 'menu.dashboard';
};

export const hasPermission = (access: AccessContext | null, name: string): boolean => {
  if (!access) return false;
  return access.isAdmin || access.all || access.permissions.includes(name);
};

export const hasMenu = (access: AccessContext | null, ident: string): boolean => {
  if (!access) return false;
  if (access.isAdmin || access.all) return true;
  return access.menus.includes(ident) || access.permissions.includes(menuPermissionName(ident));
};
