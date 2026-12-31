package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"billevents/backend/internal/accounts"
	"billevents/backend/internal/ratelimit"
)

// AccountService is the ADAPTER boundary. Our own accounts.Service fits today;
// a BillPay login client could fit tomorrow.
type AccountService interface {
	SignUp(ctx context.Context, name, email, phone, password string) (accounts.User, error)
	SignIn(ctx context.Context, identifier, password string) (accounts.User, error)
	StartSession(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, time.Time, error)
	UserForSession(ctx context.Context, token string) (accounts.User, error)
	EndSession(ctx context.Context, token string) error
	UpdateProfile(ctx context.Context, id uuid.UUID, name, email, phone string) (accounts.User, error)
	ChangePassword(ctx context.Context, id uuid.UUID, current, next, keepToken string) error
}

const (
	sessionCookie    = "be_session"
	userKey          = "user"
	longSession      = 30 * 24 * time.Hour // "remember me"
	shortSession     = 12 * time.Hour
	maxPasswordBytes = 72
)

type authHandlers struct {
	accounts  AccountService
	logger    *slog.Logger
	secure    bool               // true in production: the cookie travels over HTTPS only
	messages  *Messenger         // nil = off
	byIP      *ratelimit.Limiter // slows one computer hammering sign-in
	byAccount *ratelimit.Limiter // slows many computers guessing one account
}

func newAuthHandlers(a AccountService, logger *slog.Logger, secure bool) authHandlers {
	return authHandlers{
		accounts: a, logger: logger, secure: secure,
		byIP:      ratelimit.New(20, 20),
		byAccount: ratelimit.New(5, 5),
	}
}

// checkOrigin is a CSRF lock: a request that CHANGES something must come from one of
// our own websites. Browsers always say where such a request comes from (Origin).
func checkOrigin(allowed []string) gin.HandlerFunc {
	ok := map[string]bool{}
	for _, o := range allowed {
		ok[o] = true
	}
	return func(c *gin.Context) {
		if m := c.Request.Method; m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions {
			if origin := c.GetHeader("Origin"); origin != "" && !ok[origin] {
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return
			}
		}
		c.Next()
	}
}

// loadUser reads the session cookie. A valid one puts the user in the request;
// anything else simply leaves the request anonymous.
func (h authHandlers) loadUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookie)
		if err == nil && token != "" {
			ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
			u, err := h.accounts.UserForSession(ctx, token)
			cancel()
			if err == nil {
				c.Set(userKey, u)
			} else if !errors.Is(err, accounts.ErrNoSession) {
				h.logger.Error("session lookup", "error", err)
			}
		}
		c.Next()
	}
}

// requireUser stops anonymous requests with 401.
func requireUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := currentUser(c); !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "sign in to continue"})
			return
		}
		c.Next()
	}
}

func currentUser(c *gin.Context) (accounts.User, bool) {
	v, ok := c.Get(userKey)
	if !ok {
		return accounts.User{}, false
	}
	u, ok := v.(accounts.User)
	return u, ok
}

func (h authHandlers) limitIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.byIP.Allow(c.ClientIP()) {
			tooMany(c)
			return
		}
		c.Next()
	}
}

func tooMany(c *gin.Context) {
	c.Header("Retry-After", "60")
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many attempts. Wait a minute and try again."})
}

func (h authHandlers) setCookie(c *gin.Context, token string, expires time.Time, remember bool) {
	ck := &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
	}
	if remember {
		ck.Expires = expires
		ck.MaxAge = int(time.Until(expires).Seconds())
	}
	http.SetCookie(c.Writer, ck)
}

func (h authHandlers) clearCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode,
	})
}

func userView(u accounts.User) gin.H {
	return gin.H{
		"id": u.ID, "name": u.Name, "email": u.Email, "phone": u.Phone, "role": u.Role,
		"joinedAt": u.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// profile cleans and checks the fields shared by sign-up and "edit my details".
func profile(name, email, phone string, fail func(field, msg string)) (string, string, string) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 2 || n > 80 {
		fail("name", "enter your name, 2 to 80 characters")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		fail("email", "enter a valid email address")
	}
	phone = normalizePhone(phone)
	if !phoneFormat.MatchString(phone) {
		fail("phone", "enter an Ethiopian mobile number, e.g. 0911 234 567")
	}
	return name, email, phone
}

func checkPassword(field, password string, fail func(field, msg string)) {
	switch {
	case utf8.RuneCountInString(password) < 8:
		fail(field, "use at least 8 characters")
	case len(password) > maxPasswordBytes:
		fail(field, "use a shorter password (at most 72 characters)")
	}
}

func (h authHandlers) takenOrFail(c *gin.Context, what string, err error) {
	switch {
	case errors.Is(err, accounts.ErrEmailTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "an account already uses this email", "fields": gin.H{"email": "already registered"}})
	case errors.Is(err, accounts.ErrPhoneTaken):
		c.JSON(http.StatusConflict, gin.H{"error": "an account already uses this phone number", "fields": gin.H{"phone": "already registered"}})
	default:
		h.logger.Error(what, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

// begin starts a session and answers with the user. Shared by sign-up and sign-in.
func (h authHandlers) begin(c *gin.Context, u accounts.User, remember bool, status int) {
	ttl := shortSession
	if remember {
		ttl = longSession
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	token, expires, err := h.accounts.StartSession(ctx, u.ID, ttl)
	if err != nil {
		h.logger.Error("start session", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	h.setCookie(c, token, expires, remember)
	c.Header("Cache-Control", "no-store")
	c.JSON(status, userView(u))
}

type signUpRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Password string `json:"password"`
}

// POST /auth/signup
func (h authHandlers) signUp(c *gin.Context) {
	var req signUpRequest
	if !decodeJSON(c, &req) {
		return
	}
	fields := map[string]string{}
	fail := func(f, m string) {
		if fields[f] == "" {
			fields[f] = m
		}
	}
	name, email, phone := profile(req.Name, req.Email, req.Phone, fail)
	checkPassword("password", req.Password, fail)
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}

	// Hashing is slow on purpose, so this gets a longer limit than a database call.
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	u, err := h.accounts.SignUp(ctx, name, email, phone, req.Password)
	if err != nil {
		h.takenOrFail(c, "sign up", err)
		return
	}
	h.logger.Info("account created", "user", u.ID) // the id only: never the email, never the password
	h.begin(c, u, true, http.StatusCreated)
}

type signInRequest struct {
	ID       string `json:"id"` // email or phone
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

// POST /auth/signin
func (h authHandlers) signIn(c *gin.Context) {
	var req signInRequest
	if !decodeJSON(c, &req) {
		return
	}
	id := strings.TrimSpace(req.ID)
	if strings.Contains(id, "@") {
		id = strings.ToLower(id)
	} else {
		id = normalizePhone(id)
	}
	if id == "" || req.Password == "" || len(req.Password) > maxPasswordBytes || len(id) > 254 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong email, phone or password"})
		return
	}
	if !h.byAccount.Allow(id) {
		tooMany(c)
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	u, err := h.accounts.SignIn(ctx, id, req.Password)
	if errors.Is(err, accounts.ErrBadCredentials) {
		// One answer for "no such account" and "wrong password".
		c.JSON(http.StatusUnauthorized, gin.H{"error": "wrong email, phone or password"})
		return
	}
	if err != nil {
		h.logger.Error("sign in", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	h.begin(c, u, req.Remember, http.StatusOK)
}

// POST /auth/signout
func (h authHandlers) signOut(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil && token != "" {
		ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
		defer cancel()
		if err := h.accounts.EndSession(ctx, token); err != nil {
			h.logger.Error("sign out", "error", err)
		}
	}
	h.clearCookie(c) // even if the row was already gone, the browser forgets the ticket
	c.Status(http.StatusNoContent)
}

// GET /auth/me
func (h authHandlers) me(c *gin.Context) {
	u, _ := currentUser(c)
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, userView(u))
}

type profileRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// PUT /auth/me
func (h authHandlers) updateMe(c *gin.Context) {
	var req profileRequest
	if !decodeJSON(c, &req) {
		return
	}
	fields := map[string]string{}
	name, email, phone := profile(req.Name, req.Email, req.Phone, func(f, m string) {
		if fields[f] == "" {
			fields[f] = m
		}
	})
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}
	me, _ := currentUser(c)
	ctx, cancel := context.WithTimeout(c.Request.Context(), dbTimeout)
	defer cancel()

	u, err := h.accounts.UpdateProfile(ctx, me.ID, name, email, phone)
	if err != nil {
		h.takenOrFail(c, "update profile", err)
		return
	}
	if u.Email != me.Email || u.Phone != me.Phone {
		h.messages.ContactChanged(c.Request.Context(), me) // tells the OLD address
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, userView(u))
}

type passwordRequest struct {
	Current string `json:"current"`
	New     string `json:"new"`
}

// POST /auth/password
func (h authHandlers) changePassword(c *gin.Context) {
	var req passwordRequest
	if !decodeJSON(c, &req) {
		return
	}
	fields := map[string]string{}
	fail := func(f, m string) { fields[f] = m }
	checkPassword("new", req.New, fail)
	if req.Current == "" || len(req.Current) > maxPasswordBytes {
		fail("current", "enter your current password")
	}
	if len(fields) > 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": fields})
		return
	}
	me, _ := currentUser(c)
	token, _ := c.Cookie(sessionCookie)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	err := h.accounts.ChangePassword(ctx, me.ID, req.Current, req.New, token)
	if errors.Is(err, accounts.ErrBadCredentials) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "validation failed", "fields": gin.H{"current": "that is not your current password"}})
		return
	}
	if err != nil {
		h.logger.Error("change password", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}
	h.logger.Info("password changed", "user", me.ID)
	h.messages.PasswordChanged(c.Request.Context(), me)
	c.Status(http.StatusNoContent)
}
