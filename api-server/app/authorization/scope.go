package authorization

import "strings"

// Each policy row declares a supported scope and its initial grants.
// Required is the subset of SysAdmin grants protected throughout an installation.
// No resource or method implicitly grants itself to any group.
type Policy struct {
	Resource, Scope, Methods        string
	SysAdmin, Admin, User, Required string
}

const (
	read    = "GET"
	create  = "GET POST"
	edit    = "GET PUT"
	profile = "GET POST PUT"
	crud    = "GET POST PUT DELETE"
	none    = ""
)

var policies = []Policy{
	// Resource, scope, supported, SysAdmin, Admin, User, mandatory SysAdmin.
	{"auth", "any", read, read, none, none, none},
	{"auth", "own", read, none, none, read, none},
	{"bookingPeople", "any", crud, crud, none, none, none},
	{"bookingPeople", "own", crud, none, none, crud, none},
	{"bookings", "any", crud, crud, none, none, none},
	{"bookings", "own", crud, none, none, crud, none},
	{"bookingStatus", "any", crud, crud, none, none, none},
	{"bookingVouchers", "any", crud, crud, crud, none, none},
	{"gmailcert", "any", edit, edit, none, none, none},
	{"myBookings", "any", crud, crud, none, none, none},
	{"myBookings", "own", crud, none, none, crud, none},
	{"myProfile", "any", profile, none, none, none, none},
	{"myProfile", "own", profile, profile, none, profile, none},
	{"operations", "any", read, read, none, none, read},
	{"payments", "any", crud, crud, crud, none, none},
	{"questionnaires", "any", crud, crud, crud, none, none},
	{"refunds", "any", crud, crud, edit, none, none},
	{"seasons", "any", crud, crud, none, read, none},
	{"securityAccessLevel", "any", crud, crud, none, none, read},
	{"securityAccessScope", "any", crud, crud, none, none, read},
	{"securityAudit", "any", read, read, none, none, read},
	{"securityGroup", "any", crud, crud, none, none, crud},
	{"securityGroupResource", "any", crud, crud, none, none, crud},
	{"securityResource", "any", crud, crud, none, none, read},
	{"securityUserGroup", "any", crud, crud, none, none, crud},
	{"siteAppearance", "any", edit, edit, none, none, none},
	{"tm2Bookings", "any", create, none, none, none, none},
	{"tm2Bookings", "own", create, create, create, create, none},
	{"tm2CancellationExceptions", "any", create, none, none, none, none},
	{"tm2CancellationExceptions", "own", create, create, create, create, none},
	{"tm2Catalogue", "any", create, create, create, none, none},
	{"tm2EventResponses", "any", edit, none, none, none, none},
	{"tm2EventResponses", "own", edit, edit, edit, edit, none},
	{"tm2Events", "any", create, create, create, none, none},
	{"tm2ManualMembershipPayments", "any", create, create, create, none, none},
	{"tm2MembershipApprovals", "any", create, create, create, none, none},
	{"tm2MembershipCycles", "any", create, create, create, none, none},
	{"tm2MembershipOffers", "any", create, none, none, none, none},
	{"tm2MembershipOffers", "own", create, create, create, create, none},
	{"tm2MembershipPolicy", "any", edit, edit, edit, none, none},
	{"tm2Questionnaires", "any", crud, crud, crud, none, none},
	{"tripCostGroups", "any", crud, crud, none, read, none},
	{"tripCosts", "any", crud, crud, none, read, none},
	{"tripDifficulty", "any", crud, crud, none, read, none},
	{"trips", "any", crud, crud, "POST PUT DELETE", read, none},
	{"trips", "own", "POST PUT DELETE", none, none, none, none},
	{"tripsReport", "any", read, read, none, read, none},
	{"tripStatus", "any", crud, crud, none, read, none},
	{"tripType", "any", crud, crud, none, read, none},
	{"userAccountStatus", "any", crud, crud, none, none, none},
	{"userAgeGroups", "any", crud, crud, none, read, none},
	{"userMemberStatus", "any", crud, crud, none, read, none},
	{"users", "any", crud, crud, crud, none, profile},
}

func Policies() []Policy { return append([]Policy(nil), policies...) }

type Grant struct{ Group, Resource, Method, Scope string }

func Defaults() (initial, required []Grant) {
	for _, p := range policies {
		add := func(group, methods string, dst *[]Grant) {
			for _, method := range strings.Fields(methods) {
				*dst = append(*dst, Grant{group, p.Resource, method, p.Scope})
			}
		}
		add("sysadmin", p.SysAdmin, &initial)
		add("admin", p.Admin, &initial)
		add("user", p.User, &initial)
		add("sysadmin", p.Required, &required)
	}
	return
}

var supported = func() map[[3]string]bool {
	keys := map[[3]string]bool{}
	for _, p := range policies {
		for _, method := range strings.Fields(p.Methods) {
			keys[[3]string{strings.ToLower(p.Resource), method, p.Scope}] = true
		}
	}
	return keys
}()

func SupportsScope(resource, method, scope string) bool {
	return supported[[3]string{strings.ToLower(resource), strings.ToUpper(method), strings.ToLower(scope)}]
}
