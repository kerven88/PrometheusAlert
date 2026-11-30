package controllers

import (
	"PrometheusAlert/models"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/astaxie/beego"
	"github.com/astaxie/beego/context"
	"golang.org/x/crypto/bcrypt"
)

var sessionKey = func() []byte {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return key
}()

type LoginController struct {
	beego.Controller
}

func (c *LoginController) Prepare() {
	c.Data["AppTitle"] = beego.AppConfig.DefaultString("title", "PrometheusAlert")
}

func sessionCookie(ctx *context.Context, name, value string, age int) {
	http.SetCookie(ctx.ResponseWriter, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: ctx.Request.TLS != nil, SameSite: http.SameSiteStrictMode,
	})
}

func (c *LoginController) Get() {
	if c.Input().Get("exit") == "true" {
		for _, name := range []string{"username", "logintoken", "password"} {
			sessionCookie(c.Ctx, name, "", -1)
		}
		c.Redirect("/", http.StatusFound)
		return
	}
	c.TplName = "login.html"
}

func sessionMAC(parts ...string) string {
	mac := hmac.New(sha256.New, sessionKey)
	for _, part := range parts {
		mac.Write([]byte(strconv.Itoa(len(part)) + ":" + part))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func account(name string) (credential string, administrator bool, user models.WebAccess) {
	if name == beego.AppConfig.String("login_user") {
		return beego.AppConfig.String("login_password"), true, user
	}
	user, _ = models.WebUser(name)
	if user.Id > 0 {
		credential = strconv.FormatInt(user.Id, 10) + ":" + user.PasswordHash
	}
	return
}

func (c *LoginController) Post() {
	name := c.GetString("username")
	password := c.GetString("password")
	credential, admin, user := account(name)
	valid := false
	if admin {
		valid = name != "" && credential != "" && subtle.ConstantTimeCompare([]byte(credential), []byte(password)) == 1
	} else if user.Id > 0 {
		valid = bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) == nil
	}
	if !valid {
		c.TplName = "login.html"
		c.Data["loginerror"] = true
		return
	}
	ttl := 12 * time.Hour
	age := 0
	if c.GetString("autologin") == "on" {
		ttl = 7 * 24 * time.Hour
		age = int(ttl.Seconds())
	}
	expiry := strconv.FormatInt(time.Now().Add(ttl).Unix(), 10)
	token := expiry + "." + sessionMAC("session", name, credential, expiry)
	sessionCookie(c.Ctx, "username", hex.EncodeToString([]byte(name)), age)
	sessionCookie(c.Ctx, "logintoken", token, age)
	c.Redirect("/", http.StatusSeeOther)
}

type consoleAccount struct {
	admin bool
	user  models.WebAccess
	csrf  string
}

func currentAccount(ctx *context.Context) consoleAccount {
	username, err := ctx.Request.Cookie("username")
	if err != nil {
		return consoleAccount{}
	}
	token, err := ctx.Request.Cookie("logintoken")
	if err != nil {
		return consoleAccount{}
	}
	name, err := hex.DecodeString(username.Value)
	if err != nil || len(name) == 0 || len(name) > 512 {
		return consoleAccount{}
	}
	expiry, signature, ok := strings.Cut(token.Value, ".")
	unix, err := strconv.ParseInt(expiry, 10, 64)
	if !ok || err != nil || unix <= time.Now().Unix() {
		return consoleAccount{}
	}
	credential, admin, user := account(string(name))
	if credential == "" || !hmac.Equal([]byte(signature), []byte(sessionMAC("session", string(name), credential, expiry))) {
		return consoleAccount{}
	}
	return consoleAccount{admin: admin, user: user, csrf: sessionMAC("csrf", string(name), token.Value)}
}

func CheckAccount(ctx *context.Context) bool {
	if value, ok := ctx.Input.GetData("consoleAccount").(consoleAccount); ok {
		return value.csrf != ""
	}
	return currentAccount(ctx).csrf != ""
}
