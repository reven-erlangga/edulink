package data

import "github.com/edulink/auth/internal/feature/auth/biz"

// DevPasswordHash is the argon2id hash of "demo-password" (dev/test fixture).
const DevPasswordHash = "$argon2id$v=19$m=65536,t=3,p=4$7cxj9hM0n1/Ktfog0mqnRw$pxxj4alwI9DyO83RVpIHVnFWENiMVJV5UxSoOzUBhwE"

// DemoUsers returns one active demo user per supported role. Passwords are all
// "demo-password" and this fixture is intended for local development and tests.
func DemoUsers() []biz.User {
	roles := biz.SupportedRoles
	users := make([]biz.User, 0, len(roles))
	for i, role := range roles {
		id := "00000000-0000-0000-0000-0000000001" + twoDigits(i+1)
		users = append(users, biz.User{
			ID:             id,
			OrganizationID: "00000000-0000-0000-0000-000000000001",
			Tenant:         "demo",
			Email:          role + "@demo.sch.id",
			FullName:       "Demo " + role,
			PasswordHash:   DevPasswordHash,
			Roles:          []string{role},
			IsActive:       true,
		})
	}
	return users
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	if n < 100 {
		return string(rune('0'+n/10)) + string(rune('0'+n%10))
	}
	return "00"
}
