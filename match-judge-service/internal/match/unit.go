package match

var UnitTable = map[string]struct{}{
	"th": {},
	"tw": {},
	"la": {},
	"pu": {},
	"ta": {},
	"ma": {},
}

func IsValidUnit(name string) bool {
	_, exists := UnitTable[name]
	return exists
}
