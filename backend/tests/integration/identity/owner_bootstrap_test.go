package identity_test

import (
	"testing"

	"maderera/backend/tests/integration/testhelper"
)

func TestOwner_BootstrapAndInitialPasswordMustChange(t *testing.T) {
	env := testhelper.SetupTestEnv(t)
	if env == nil {
		return
	}

	ownerEmail := "dueno.bootstrap@madererasjt.pe"
	ownerPass := "ClaveInicialBootstrap2026!"
	ownerName := "Dueño Real"

	// 1. Ejecutar bootstrap cuando no existen usuarios (con datos de entorno)
	err := env.Identity.BootstrapOwnerUC.Execute(env.Ctx, ownerEmail, ownerPass, ownerName)
	if err != nil {
		t.Fatalf("error en bootstrap inicial: %v", err)
	}

	owner, err := env.Identity.UserRepo.GetByEmail(env.Ctx, ownerEmail)
	if err != nil || owner == nil {
		t.Fatalf("el dueno debio ser creado por el bootstrap: %v", err)
	}

	if !owner.MustChangePassword {
		t.Errorf("dueno inicial debio crearse con must_change_password=true")
	}
	if owner.RoleID != "dueño" {
		t.Errorf("rol debio ser 'dueño', obtuvo '%s'", owner.RoleID)
	}
	if owner.FullName != ownerName {
		t.Errorf("nombre debio ser '%s', obtuvo '%s'", ownerName, owner.FullName)
	}

	// 2. Intentar ejecutar bootstrap nuevamente con otra clave -> No debe sobreescribir ni cambiar nada
	err = env.Identity.BootstrapOwnerUC.Execute(env.Ctx, ownerEmail, "OtraClaveDistinta999!", "Otro Nombre")
	if err != nil {
		t.Fatalf("segunda ejecucion de bootstrap no debe fallar: %v", err)
	}

	ownerAfter, _ := env.Identity.UserRepo.GetByEmail(env.Ctx, ownerEmail)
	if ownerAfter.PasswordHash != owner.PasswordHash {
		t.Errorf("el hash del dueno no debio cambiar en ejecucion posterior de bootstrap")
	}
}
