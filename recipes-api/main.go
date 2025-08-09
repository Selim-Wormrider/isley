package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

/*
Env:
ISLEY_DB_HOST=postgres
ISLEY_DB_PORT=5432
ISLEY_DB_USER=mycotrak
ISLEY_DB_PASSWORD=supersecret
ISLEY_DB_NAME=mycotrakdb
Optional:
RECIPES_API_PORT=9000
RECIPES_API_ALLOW_ORIGINS=http://localhost:8080
*/

type Recipe struct {
	ID          int64          `json:"id"`
	Name        string         `json:"name"`
	Category    string         `json:"category"`
	Notes       string         `json:"notes,omitempty"`
	Version     *RecipeVersion `json:"version,omitempty"`
	Ingredients []Ingredient   `json:"ingredients"`
}
type RecipeVersion struct {
	Tag      string   `json:"tag"`
	Moisture *float64 `json:"moisture,omitempty"`
	Notes    string   `json:"notes,omitempty"`
}
type Ingredient struct {
	Name string   `json:"name"`
	Kind string   `json:"kind"`
	Qty  *float64 `json:"qty,omitempty"`
	Unit string   `json:"unit"`
}

type App struct {
	DB    *pgxpool.Pool
	Allow []string
}

func main() {
	cfg := mustConfig()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.pgConnString())
	must(err)
	defer pool.Close()
	app := &App{DB: pool, Allow: cfg.allowOrigins}

	r := gin.Default()
	r.Use(app.cors())

	api := r.Group("/api/mycotrak")
	{
		api.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
		api.GET("/recipes", app.listRecipes)
		api.POST("/recipes", app.createRecipe)
		api.GET("/recipes/:id", app.getRecipe)
		api.PUT("/recipes/:id", app.updateRecipe)
		api.DELETE("/recipes/:id", app.deleteRecipe)
	}

	addr := fmt.Sprintf(":%d", cfg.port)
	fmt.Printf("Recipes API listening on %s\n", addr)
	must(r.Run(addr))
}

// --- config

type config struct {
	host, user, pass, name string
	portDB                 int
	port                   int
	allowOrigins           []string
}

func mustConfig() config {
	get := func(k, def string) string {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
		return def
	}
	atoi := func(s string, def int) int {
		if s == "" {
			return def
		}
		if n, err := strconv.Atoi(s); err == nil {
			return n
		}
		return def
	}
	allow := strings.Split(get("RECIPES_API_ALLOW_ORIGINS", "http://localhost:8080"), ",")
	for i := range allow {
		allow[i] = strings.TrimSpace(allow[i])
	}
	return config{
		host:         get("ISLEY_DB_HOST", "postgres"),
		user:         get("ISLEY_DB_USER", "mycotrak"),
		pass:         get("ISLEY_DB_PASSWORD", "supersecret"),
		name:         get("ISLEY_DB_NAME", "mycotrakdb"),
		portDB:       atoi(get("ISLEY_DB_PORT", "5432"), 5432),
		port:         atoi(get("RECIPES_API_PORT", "9000"), 9000),
		allowOrigins: allow,
	}
}
func (c config) pgConnString() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s", c.user, c.pass, c.host, c.portDB, c.name)
}
func must(err error) { if err != nil { panic(err) } }

// --- CORS

func (a *App) cors() gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(a.Allow))
	for _, o := range a.Allow { allowed[o] = struct{}{} }
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if _, ok := allowed[origin]; ok {
				c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
				c.Writer.Header().Set("Vary", "Origin")
				c.Writer.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
				c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
		}
		if c.Request.Method == http.MethodOptions { c.AbortWithStatus(http.StatusNoContent); return }
		c.Next()
	}
}

// --- handlers

func (a *App) listRecipes(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c, 5*time.Second); defer cancel()
	rows, err := a.DB.Query(ctx, `
		SELECT r.id, r.name, r.category, COALESCE(r.notes,''), 
		       rv.version, rv.moisture_target_pct, COALESCE(rv.notes,'')
		FROM recipes r
		LEFT JOIN recipe_versions rv ON rv.recipe_id = r.id
		ORDER BY r.id DESC`)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	defer rows.Close()

	var out []Recipe
	for rows.Next() {
		var r Recipe
		var tag, vnotes string
		var moisture *float64
		if err := rows.Scan(&r.ID, &r.Name, &r.Category, &r.Notes, &tag, &moisture, &vnotes); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return
		}
		if tag != "" || moisture != nil || vnotes != "" {
			r.Version = &RecipeVersion{Tag: tag, Moisture: moisture, Notes: vnotes}
		}
		ings, err := a.ingredientsFor(ctx, r.ID)
		if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
		r.Ingredients = ings
		out = append(out, r)
	}
	c.JSON(http.StatusOK, out)
}

func (a *App) getRecipe(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64); if err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"}); return }
	ctx, cancel := context.WithTimeout(c, 5*time.Second); defer cancel()

	var r Recipe
	var tag, vnotes string
	var moisture *float64
	err = a.DB.QueryRow(ctx, `
		SELECT r.id, r.name, r.category, COALESCE(r.notes,''), 
		       rv.version, rv.moisture_target_pct, COALESCE(rv.notes,'')
		FROM recipes r
		LEFT JOIN recipe_versions rv ON rv.recipe_id = r.id
		WHERE r.id = $1`, id).
		Scan(&r.ID, &r.Name, &r.Category, &r.Notes, &tag, &moisture, &vnotes)
	if err != nil { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}); return }

	if tag != "" || moisture != nil || vnotes != "" {
		r.Version = &RecipeVersion{Tag: tag, Moisture: moisture, Notes: vnotes}
	}
	ings, err := a.ingredientsFor(ctx, r.ID)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	r.Ingredients = ings
	c.JSON(http.StatusOK, r)
}

func (a *App) createRecipe(c *gin.Context) {
	var in Recipe
	if err := c.ShouldBindJSON(&in); err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()}); return }
	if strings.TrimSpace(in.Name) == "" { c.JSON(http.StatusBadRequest, gin.H{"error": "name required"}); return }
	if in.Category == "" { in.Category = "substrate" }
	// Validate ingredients: name + qty required (unit defaults handled separately)
	for _, ing := range in.Ingredients {
		if strings.TrimSpace(ing.Name) == "" { continue }
		if ing.Qty == nil { c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("ingredient \"%s\" requires a quantity", ing.Name)}); return }
	}

	ctx, cancel := context.WithTimeout(c, 10*time.Second); defer cancel()
	tx, err := a.DB.Begin(ctx); if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	defer tx.Rollback(ctx)

	var rid int64
	err = tx.QueryRow(ctx, `INSERT INTO recipes(name, category, notes) VALUES ($1,$2,$3) RETURNING id`, in.Name, in.Category, in.Notes).Scan(&rid)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }

	var rvid *int64
	if in.Version != nil {
		var idv int64
		err = tx.QueryRow(ctx, `
			INSERT INTO recipe_versions(recipe_id, version, moisture_target_pct, notes)
			VALUES ($1,$2,$3,$4) RETURNING id`,
			rid, nullIfEmpty(in.Version.Tag), in.Version.Moisture, in.Version.Notes).Scan(&idv)
		if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
		rvid = &idv
	}

	if rvid != nil {
		for _, ing := range in.Ingredients {
			if strings.TrimSpace(ing.Name) == "" { continue }
			_, err = tx.Exec(ctx, `
				INSERT INTO recipe_ingredients(recipe_version_id, name, kind, qty_value_si, qty_unit_si)
				VALUES ($1,$2,$3,$4,$5)`,
				*rvid, ing.Name, kindOrDefault(ing.Kind), ing.Qty, unitOrDefault(ing.Unit))
			if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
		}
	}

	if err = tx.Commit(ctx); err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	c.JSON(http.StatusCreated, gin.H{"id": rid})
}

func (a *App) updateRecipe(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64); if err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"}); return }
	var in Recipe
	if err := c.ShouldBindJSON(&in); err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()}); return }
	for _, ing := range in.Ingredients {
		if strings.TrimSpace(ing.Name) == "" { continue }
		if ing.Qty == nil { c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("ingredient \"%s\" requires a quantity", ing.Name)}); return }
	}

	ctx, cancel := context.WithTimeout(c, 10*time.Second); defer cancel()
	tx, err := a.DB.Begin(ctx); if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `UPDATE recipes SET name=$1, category=$2, notes=$3, updated_at=NOW() WHERE id=$4`, in.Name, in.Category, in.Notes, id)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }

	var rvid int64
	err = tx.QueryRow(ctx, `
		INSERT INTO recipe_versions(recipe_id, version, moisture_target_pct, notes)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT (recipe_id, version) DO UPDATE
		  SET moisture_target_pct = EXCLUDED.moisture_target_pct,
		      notes = EXCLUDED.notes,
		      updated_at = NOW()
		RETURNING id`,
		id, nullIfEmpty(in.Version.Tag), in.Version.Moisture, in.Version.Notes).Scan(&rvid)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }

	_, err = tx.Exec(ctx, `DELETE FROM recipe_ingredients WHERE recipe_version_id=$1`, rvid)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }

	for _, ing := range in.Ingredients {
		if strings.TrimSpace(ing.Name) == "" { continue }
		_, err = tx.Exec(ctx, `
			INSERT INTO recipe_ingredients(recipe_version_id, name, kind, qty_value_si, qty_unit_si)
			VALUES ($1,$2,$3,$4,$5)`,
			rvid, ing.Name, kindOrDefault(ing.Kind), ing.Qty, unitOrDefault(ing.Unit))
		if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	}

	if err = tx.Commit(ctx); err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) deleteRecipe(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64); if err != nil { c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"}); return }
	ctx, cancel := context.WithTimeout(c, 10*time.Second); defer cancel()

	ct, err := a.DB.Exec(ctx, `DELETE FROM recipes WHERE id=$1`, id)
	if err != nil { c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()}); return }
	if ct.RowsAffected() == 0 { c.JSON(http.StatusNotFound, gin.H{"error": "not found"}); return }
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) ingredientsFor(ctx context.Context, recipeID int64) ([]Ingredient, error) {
	rows, err := a.DB.Query(ctx, `
		SELECT ri.name, ri.kind, ri.qty_value_si, ri.qty_unit_si
		FROM recipe_versions rv
		JOIN recipe_ingredients ri ON ri.recipe_version_id = rv.id
		WHERE rv.recipe_id = $1
		ORDER BY ri.id ASC`, recipeID)
	if err != nil { return nil, err }
	defer rows.Close()
	var out []Ingredient
	for rows.Next() {
		var ing Ingredient
		if err := rows.Scan(&ing.Name, &ing.Kind, &ing.Qty, &ing.Unit); err != nil { return nil, err }
		out = append(out, ing)
	}
	return out, nil
}

type configAlias = config

func nullIfEmpty(s string) *string { s = strings.TrimSpace(s); if s == "" { return nil }; return &s }
func kindOrDefault(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	switch s {
	case "component", "additive", "supplement":
		return s
	default:
		return "component"
	}
}
func unitOrDefault(s string) string {
	s = strings.TrimSpace(s)
	switch s {
	case "g","kg","mL","L":
		return s
	default:
		return "g"
	}
}

// small helper for explicit JSON error (unused but handy for future)
func jsonErr(w http.ResponseWriter, status int, err error) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

