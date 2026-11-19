package domain

type Permission string

const (
	PermissionViewStock          Permission = "ver_stock"
	PermissionRegisterIngress    Permission = "registrar_ingresos"
	PermissionRegisterExit       Permission = "registrar_salidas"
	PermissionRegisterAdjustment Permission = "registrar_ajuste"
	PermissionRegisterReversal   Permission = "registrar_reversion"
	PermissionRegisterTransfer   Permission = "registrar_transferencia"
	PermissionRegisterCut        Permission = "registrar_corte"
	PermissionImportOpening      Permission = "importar_apertura"
	PermissionViewCosts          Permission = "ver_costos_compra"
	PermissionCompleteCost       Permission = "completar_costos"
	PermissionAdjustCost         Permission = "ajustar_costos"
	PermissionManageCatalog      Permission = "administrar_catalogo"
	PermissionManageWarehouses   Permission = "administrar_sedes"
	PermissionManageUsers        Permission = "administrar_usuarios"
)

// Identificadores de roles sin tilde
const (
	RoleDueno            = "dueno"
	RoleAdministrativo   = "administrativo"
	RoleVentas           = "ventas"
	RoleEncargadoAlmacen = "encargado_almacen"
)

// RolePermissions mapea cada rol a su lista autoritativa de permisos de Fase 2
var RolePermissions = map[string][]Permission{
	RoleDueno: {
		PermissionViewStock,
		PermissionRegisterIngress,
		PermissionRegisterExit,
		PermissionRegisterAdjustment,
		PermissionRegisterReversal,
		PermissionRegisterTransfer,
		PermissionRegisterCut,
		PermissionImportOpening,
		PermissionViewCosts,
		PermissionCompleteCost,
		PermissionAdjustCost,
		PermissionManageCatalog,
		PermissionManageWarehouses,
		PermissionManageUsers,
	},
	RoleAdministrativo: {
		PermissionViewStock,
		PermissionRegisterIngress,
		PermissionRegisterExit,
		PermissionRegisterAdjustment,
		PermissionRegisterReversal,
		PermissionRegisterTransfer,
		PermissionRegisterCut,
		PermissionImportOpening,
		PermissionViewCosts,
		PermissionCompleteCost,
		PermissionAdjustCost,
		PermissionManageCatalog,
	},
	RoleVentas: {
		PermissionViewStock,
		PermissionRegisterExit,
		PermissionRegisterTransfer, // Solo recepcionar en su sede
	},
	RoleEncargadoAlmacen: {
		PermissionViewStock,
		PermissionRegisterIngress,
		PermissionRegisterExit,
		PermissionRegisterAdjustment,
		PermissionRegisterReversal,
		PermissionRegisterTransfer,
		PermissionRegisterCut,
	},
}

// NormalizeRole normaliza alias habituales a identificadores canónicos sin tilde
func NormalizeRole(role string) string {
	switch role {
	case "dueño", "dueno":
		return RoleDueno
	case "administrativo":
		return RoleAdministrativo
	case "ventas":
		return RoleVentas
	case "encargado", "encargado_almacen":
		return RoleEncargadoAlmacen
	default:
		return role
	}
}

// HasPermission evalúa si el rol especificado tiene asignado el permiso requerido
func HasPermission(role string, p Permission) bool {
	normalized := NormalizeRole(role)
	perms, ok := RolePermissions[normalized]
	if !ok {
		return false
	}
	for _, perm := range perms {
		if perm == p {
			return true
		}
	}
	return false
}

// IsGlobalRole indica si el rol tiene alcance omnisciente sobre todas las sedes (Dueño)
func IsGlobalRole(role string) bool {
	return NormalizeRole(role) == RoleDueno
}
