package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"regexp"
	"strings"
	"time"

	validation "ganigeorgiev.com/pocketbase/ozzo-validation/v4"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/mails"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

//go:embed mothership_signup_words.txt
var signupWordsText string

var signupWords = strings.Fields(signupWordsText)

var instanceNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{2,39}$`)

// registerSignupRoutes is the dashboard's signup: GET /api/signup checks a name (or suggests one) and POST /api/signup
// creates the user and their first instance in one transaction, then sends the verification email.
func registerSignupRoutes(e *core.ServeEvent) {
	e.Router.GET("/api/signup", handleSignupCheck)
	e.Router.POST("/api/signup", handleSignupConfirm)
}

// signupError is the error shape the dashboard and CLI read: the message on the field. A request the caller can fix
// (code invalid, required, exists) is a 400; a failure on our side (code fail) is a 500.
func signupError(field, code, message string) error {
	status := http.StatusBadRequest
	if code == "fail" {
		status = http.StatusInternalServerError
	}
	return apis.NewApiError(status, message, map[string]any{field: validation.NewError(code, message)})
}

// instanceNameFree reports whether a new or renamed instance can take name: not reserved and not in use.
func instanceNameFree(app core.App, name string) bool {
	if instanceNameReserved(name) {
		return false
	}
	_, err := app.FindFirstRecordByData("instances", "subdomain", name)
	return err != nil
}

func handleSignupCheck(re *core.RequestEvent) error {
	name := strings.TrimSpace(re.Request.URL.Query().Get("name"))
	if name != "" {
		if !instanceNameRe.MatchString(name) {
			return signupError("instanceName", "invalid", "Instance name must begin with a letter, be between 3-40 characters, and can only contain a-z, 0-9, and hyphen (-).")
		}
		if !instanceNameFree(re.App, name) {
			return signupError("instanceName", "exists", "Instance name "+name+" is not available.")
		}
		return re.JSON(http.StatusOK, map[string]any{"instanceName": name})
	}
	for range 100 {
		slug := signupWords[rand.IntN(len(signupWords))] + "-" + signupWords[rand.IntN(len(signupWords))]
		if instanceNameFree(re.App, slug) {
			return re.JSON(http.StatusOK, map[string]any{"instanceName": slug})
		}
	}
	return re.JSON(http.StatusOK, map[string]any{"instanceName": time.Now().UnixMilli()})
}

func handleSignupConfirm(re *core.RequestEvent) error {
	raw, _ := io.ReadAll(io.LimitReader(re.Request.Body, 1<<20))
	var body struct {
		Email        string `json:"email"`
		Password     string `json:"password"`
		InstanceName string `json:"instanceName"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return apis.NewBadRequestError("Error parsing payload. You call this JSON? "+string(raw), err)
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	password := strings.TrimSpace(body.Password)
	name := strings.TrimSpace(body.InstanceName)
	version := ""
	if vs := selectableVersions(re.App); len(vs) > 0 {
		version = vs[0]
	}
	switch {
	case email == "":
		return signupError("email", "required", "Email is required")
	case password == "":
		return signupError("password", "required", "Password is required")
	case name == "":
		return signupError("instanceName", "required", "Instance name is required")
	}
	if _, err := re.App.FindFirstRecordByData("users", "email", email); err == nil {
		return signupError("email", "exists", "That user account already exists. Try a password reset.")
	}

	var user *core.Record
	err := re.App.RunInTransaction(func(tx core.App) error {
		users, err := tx.FindCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		user = core.NewRecord(users)
		user.Set("username", uniqueUsername(tx, "user"+security.RandomStringWithAlphabet(5, "123456789")))
		user.SetEmail(email)
		user.Set("subscription", "free")
		user.Set("subscription_quantity", 0)
		user.Set("subscription_status", "lapsed")
		user.Set("volume_storage_used", 0)
		user.Set("object_storage_used", 0)
		user.SetPassword(password)
		if err := tx.Save(user); err != nil {
			return signupError("email", "fail", "Could not create user: "+err.Error())
		}

		instances, err := tx.FindCollectionByNameOrId("instances")
		if err != nil {
			return err
		}
		inst := core.NewRecord(instances)
		inst.Set("subdomain", name)
		inst.Set("status", "idle")
		inst.Set("power", true)
		inst.Set("autoVacuum", true)
		inst.Set("dev", true)
		inst.Set("version", version)
		err = tx.Save(inst)
		if err == nil {
			err = addInstanceOwner(tx, inst.Id, user.Id, true)
		}
		if err != nil {
			if strings.Contains(err.Error(), " UNIQUE ") {
				return signupError("instanceName", "exists", "Instance name was taken, sorry about that. Try another.")
			}
			return signupError("instanceName", "fail", "Could not create instance: "+err.Error())
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := mails.SendRecordVerification(re.App, user); err != nil {
		re.App.Logger().Error("signup: verification email", "user", user.Id, "error", err)
	}
	return re.JSON(http.StatusOK, map[string]any{"status": "ok"})
}

// uniqueUsername is base, or base plus random digits when a user already has it (case-insensitive).
func uniqueUsername(app core.App, base string) string {
	name := base
	for i := range 10 {
		n, err := app.CountRecords("users", dbx.NewExp("LOWER([[username]])={:u}", dbx.Params{"u": strings.ToLower(name)}))
		if err == nil && n == 0 {
			break
		}
		name = base + security.RandomStringWithAlphabet(3+i, "123456789")
	}
	return name
}

// addInstanceOwner makes userID the owner of a new instance (an `instance_owners` row). Call it in the transaction
// that saved the instance.
func addInstanceOwner(app core.App, instanceID, userID string, syncLogin bool) error {
	col, err := app.FindCollectionByNameOrId("instance_owners")
	if err != nil {
		return err
	}
	row := core.NewRecord(col)
	row.Set("instance", instanceID)
	row.Set("user", userID)
	row.Set("sync_login", syncLogin)
	return app.Save(row)
}
