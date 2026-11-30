import { Component } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter, Router, RouterOutlet } from '@angular/router';
import { routes } from './app.routes';
import { AuthStore } from './core/state/auth.store';
import { UserRole } from './core/models/auth.models';

@Component({
  selector: 'app-test-route-host',
  standalone: true,
  imports: [RouterOutlet],
  template: '<router-outlet></router-outlet>'
})
class TestHostComponent {}

interface RouteExpectation {
  path: string;
  allowedRoles: UserRole[];
}

const PROTECTED_ROUTE_MATRIX: RouteExpectation[] = [
  { path: '/', allowedRoles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] },
  { path: '/salud', allowedRoles: ['dueño', 'administrativo'] },
  { path: '/usuarios', allowedRoles: ['dueño'] },
  { path: '/sedes', allowedRoles: ['dueño'] },
  { path: '/catalogo', allowedRoles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] },
  { path: '/inventario/stock', allowedRoles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] },
  { path: '/inventario/ingresos/nuevo', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen'] },
  { path: '/inventario/salidas/nueva', allowedRoles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] },
  { path: '/inventario/ajustes/nuevo', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen'] },
  { path: '/inventario/cortes/nuevo', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen'] },
  { path: '/inventario/kardex', allowedRoles: ['dueño', 'administrativo', 'ventas', 'encargado_almacen'] },
  { path: '/inventario/costos-pendientes', allowedRoles: ['dueño', 'administrativo'] },
  { path: '/inventario/aperturas/costos-pendientes', allowedRoles: ['dueño', 'administrativo'] },
  { path: '/inventario/carga-inicial', allowedRoles: ['dueño', 'administrativo'] },
  { path: '/inventario/stock/no-regularizado', allowedRoles: ['dueño', 'administrativo'] },
  { path: '/transferencias/pendientes', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen', 'ventas'] },
  { path: '/transferencias/nueva', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen'] },
  { path: '/transferencias/recibir/tr-123', allowedRoles: ['dueño', 'administrativo', 'encargado_almacen', 'ventas'] },
  { path: '/alertas', allowedRoles: ['dueño', 'administrativo'] }
];

const ALL_ROLES: UserRole[] = ['dueño', 'administrativo', 'ventas', 'encargado_almacen'];

describe('Matriz de rutas reales y guards con Angular Router', () => {
  let router: Router;
  let store: AuthStore;
  let fixture: ComponentFixture<TestHostComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [TestHostComponent],
      providers: [
        provideRouter(routes),
        provideHttpClient(),
        provideHttpClientTesting(),
        AuthStore
      ]
    }).compileComponents();

    router = TestBed.inject(Router);
    store = TestBed.inject(AuthStore);
    store.setInitializing(false);
    fixture = TestBed.createComponent(TestHostComponent);
  });

  async function navigateAndSettle(url: string): Promise<string> {
    await router.navigateByUrl(url);
    await fixture.whenStable();
    await new Promise((resolve) => setTimeout(resolve, 0));
    await fixture.whenStable();
    return router.url;
  }

  function loginAs(role: UserRole, mustChangePassword: boolean): void {
    store.setSession('jwt-' + role, {
      id: 'user-' + role,
      email: `${role}@madererasjt.pe`,
      fullName: `Usuario ${role}`,
      role,
      mustChangePassword,
      warehouses: ['wh-1']
    });
  }

  it('usuario sin autenticar solo abre /login y es redirigido a /login en rutas protegidas y /cambiar-clave', async () => {
    store.clearSession();

    expect(await navigateAndSettle('/login')).toBe('/login');
    expect(await navigateAndSettle('/')).toBe('/login');
    expect(await navigateAndSettle('/catalogo')).toBe('/login');
    expect(await navigateAndSettle('/inventario/stock')).toBe('/login');
    expect(await navigateAndSettle('/transferencias/nueva')).toBe('/login');
    expect(await navigateAndSettle('/alertas')).toBe('/login');
    expect(await navigateAndSettle('/cambiar-clave')).toBe('/login');
  });

  it('usuario con mustChangePassword=true abre /cambiar-clave y es redirigido a /cambiar-clave desde cualquier ruta de contenido', async () => {
    loginAs('dueño', true);

    expect(await navigateAndSettle('/cambiar-clave')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/catalogo')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/inventario/stock')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/transferencias/pendientes')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/alertas')).toBe('/cambiar-clave');
    expect(await navigateAndSettle('/usuarios')).toBe('/cambiar-clave');
  });

  for (const role of ALL_ROLES) {
    it(`rol "${role}" con mustChangePassword=false abre rutas permitidas, es redirigido a / en prohibidas y en /cambiar-clave`, async () => {
      loginAs(role, false);

      // passwordChangeGuard solo protege /cambiar-clave: si mustChangePassword=false, redirige a /
      const changePwdFinalUrl = await navigateAndSettle('/cambiar-clave');
      expect(changePwdFinalUrl).toBe('/');

      for (const entry of PROTECTED_ROUTE_MATRIX) {
        const finalUrl = await navigateAndSettle(entry.path);
        const isAllowed = entry.allowedRoles.includes(role);
        if (isAllowed) {
          expect(finalUrl).toBe(entry.path);
        } else {
          expect(finalUrl).toBe('/');
        }
      }
    });
  }
});
