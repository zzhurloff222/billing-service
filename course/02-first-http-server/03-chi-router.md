# Урок 2.3. Маршрутизатор `chi`

> **Цель урока:** понять, чего не хватает в «голом» `net/http`, и заменить его на `chi` — лёгкий маршрутизатор, на котором живёт `billing-service`. К концу урока ты сможешь без шифра прочитать файл `internal/service/service_route.go`.

---

## Что не так с `net/http` сам по себе

Прошлые два урока мы писали сервера на чистом `net/http`. Работает, но как только API становится чуть-чуть серьёзнее — упираешься в три проблемы.

### 1. Нет нормальных параметров в пути

Хочешь ручку `GET /users/42`, где `42` — это id пользователя? В чистом `net/http` так напрямую сделать нельзя. Придётся регистрировать `/users/` (с слэшем!) и руками парсить путь:

```go
http.HandleFunc("/users/", func(w http.ResponseWriter, r *http.Request) {
    idStr := strings.TrimPrefix(r.URL.Path, "/users/")
    id, err := strconv.Atoi(idStr)
    // ... 5 строк проверок ...
})
```

Это уродливо. И повторяется в каждой ручке.

### 2. Нет разделения по методам

В `net/http` обработчик регистрируется на **путь**, а не на пару «путь + метод». Поэтому:

```go
http.HandleFunc("/users", func(w http.ResponseWriter, r *http.Request) {
    switch r.Method {
    case http.MethodGet:
        listUsers(w, r)
    case http.MethodPost:
        createUser(w, r)
    default:
        http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
    }
})
```

Тоже работает, но в каждой ручке — этот `switch`. Глаз устаёт.

### 3. Нет групп и middleware

Хочешь, чтобы все ручки `/api/v1/...` имели один префикс и общую авторизацию? В чистом `net/http` это делается через громоздкие обёртки. Не страшно, но неудобно.

**Вывод.** Голый `net/http` — отличная **основа**, но в реальных проектах поверх неё всегда ставят роутер. Вариантов много (`gorilla/mux`, `gin`, `echo`...). В Go-сообществе один из самых популярных и идиоматичных — **`chi`**.

---

## Что такое `chi`

`chi` — это маленький (несколько тысяч строк) маршрутизатор, у которого три суперсилы:

1. **Идиоматичный.** Использует тот же `net/http`-интерфейс. Любой handler из стандартной библиотеки работает с `chi`. Никаких «своих» интерфейсов.
2. **Лёгкий.** Никаких лишних зависимостей.
3. **Удобный.** Параметры в пути, группы, middleware — всё «как должно быть».

В `billing-service` именно `chi` и используется. Мы его уже видели:

```9:15:internal/service/service_route.go
func (srv *Service) route() {
	srv.mux.Use(chimw.RealIP)
	srv.mux.Use(chimw.RequestID)
	srv.mux.Use(chimw.Recoverer)

	srv.mux.Mount("/", handler.Mount())
}
```

К концу этого урока тут не должно остаться ничего непонятного.

---

## Готовим песочницу

Прежде чем поставить `chi`, нам нужно превратить нашу учебную папку в **Go-модуль**. Без этого внешние библиотеки не подключатся.

В терминале:

```bash
cd path/to/billing-service/course
mkdir -p playground/server03
cd playground/server03

go mod init server03
```

После `go mod init` в папке появился файл `go.mod`:

```text
module server03

go 1.25
```

> **Что это вообще такое?**
> `go.mod` — паспорт твоего проекта. Внутри написано имя модуля и его зависимости. Когда ты делаешь `go get something`, Go дописывает запись сюда. Подробно про модули — в Части 3, сейчас просто знай: **без `go.mod` Go не сможет качать сторонние библиотеки**.

Теперь ставим `chi`:

```bash
go get github.com/go-chi/chi/v5
```

В `go.mod` появится строка с зависимостью, и рядом возникнет `go.sum` — это «слепок» для проверки целостности зависимостей. Не редактируй его руками, Go сам всё сделает.

---

## Первый сервер на `chi`

Создай в `playground/server03/` файл `main.go`:

```go
package main

import (
    "encoding/json"
    "log"
    "net/http"

    "github.com/go-chi/chi/v5"
)

func main() {
    r := chi.NewRouter()

    r.Get("/ping", func(w http.ResponseWriter, req *http.Request) {
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
    })

    log.Println("server starting on :8080")
    if err := http.ListenAndServe(":8080", r); err != nil {
        log.Fatal(err)
    }
}
```

Что изменилось по сравнению с прошлыми уроками:

1. Импортируем `github.com/go-chi/chi/v5`.
2. Создаём свой роутер: `r := chi.NewRouter()`. Никакого глобального `DefaultServeMux`.
3. Регистрируем ручку через `r.Get(...)` — сразу видно, что метод `GET`.
4. В `ListenAndServe` передаём **сам роутер** вместо `nil`. То есть «обрабатывай запросы через этот mux».

Запускаем:

```bash
go run main.go
curl http://localhost:8080/ping
# {"status":"ok"}
```

---

## Методы — каждому свой

Тут уже без `switch`:

```go
r.Get("/users", listUsers)
r.Post("/users", createUser)
r.Get("/users/{id}", getUser)
r.Put("/users/{id}", updateUser)
r.Delete("/users/{id}", deleteUser)
```

`chi` сам разрулит, какой обработчик звать в зависимости от метода. Если придёт `POST /users/{id}` — а такого мы не регистрировали — сам ответит `405 Method Not Allowed`. Без нашего участия.

---

## Параметры в пути

Самая частая «фишка», ради которой берут роутер. Регистрируем путь с **переменной частью**:

```go
r.Get("/users/{id}", func(w http.ResponseWriter, req *http.Request) {
    id := chi.URLParam(req, "id")
    fmt.Fprintf(w, "user id: %s\n", id)
})
```

`{id}` — заглушка. Реальное значение достаём через `chi.URLParam(req, "id")`. Возвращается **строка** — если нужно число, парси сам через `strconv.Atoi`.

Можно вкладывать сколько угодно:

```go
r.Get("/users/{userID}/orders/{orderID}", ...)
```

И все параметры доступны через `chi.URLParam`.

> **Не путай с query.** `/users/{id}` — параметр в **пути** (часть URL: `/users/42`). А `?name=Vlad` — параметр в **query**, читается через `r.URL.Query().Get("name")`. Это разные вещи.

---

## Группы маршрутов: `Route` и `Mount`

Когда у тебя 20 ручек, и часть из них висит на префиксе `/api/v1`, а часть — на `/admin`, — хочется не повторять префикс в каждой строке.

### `Route` — группа по префиксу

```go
r.Route("/api/v1", func(r chi.Router) {
    r.Get("/users", listUsers)
    r.Post("/users", createUser)
    r.Get("/users/{id}", getUser)
})
```

Внутри `Route` все пути автоматически получают префикс `/api/v1`. То есть `r.Get("/users", ...)` внутри блока == `GET /api/v1/users` снаружи.

### `Mount` — подключить готовый sub-router

`Mount` — это «возьми вот этот другой роутер целиком и прицепи его на префикс». Очень удобно, когда хочется хранить роутинг в **отдельном пакете**:

```go
// в файле handler/mount.go
func Mount() http.Handler {
    r := chi.NewRouter()
    r.Get("/ping", pingHandler)
    return r
}

// в main.go
mainRouter.Mount("/", handler.Mount())
```

Звучит знакомо? Это **в точности** то, как устроен `billing-service`. Открой:

```9:15:internal/service/service_route.go
func (srv *Service) route() {
	srv.mux.Use(chimw.RealIP)
	srv.mux.Use(chimw.RequestID)
	srv.mux.Use(chimw.Recoverer)

	srv.mux.Mount("/", handler.Mount())
}
```

И в самом `handler.Mount()`:

```9:16:internal/handler/mount.go
func Mount() http.Handler {
	var (
		mux = chi.NewRouter()
		h   = handler{}
	)
	mux.Get("/ping", h.ping)
	return mux
}
```

Что мы делаем сейчас руками — там сделано в реальном проекте. Один в один.

---

## Middleware — на минутку

`Middleware` — это «прослойка», которая видит **каждый** запрос до того, как он дойдёт до handler-а, и **каждый** ответ — после. Используется для логирования, авторизации, recovery после паник, добавления `Request-ID` и т.д.

В `chi` есть готовые middleware в подпакете `chi/v5/middleware`:

```go
import (
    "github.com/go-chi/chi/v5"
    "github.com/go-chi/chi/v5/middleware"
)

r := chi.NewRouter()
r.Use(middleware.Logger)
r.Use(middleware.Recoverer)
r.Use(middleware.RequestID)
```

| Middleware            | Что делает                                                   |
| --------------------- | ------------------------------------------------------------ |
| `middleware.Logger`   | логирует каждый запрос: метод, путь, статус, время           |
| `middleware.Recoverer`| ловит `panic` в handler-ах и возвращает `500` вместо падения |
| `middleware.RequestID`| вешает уникальный id на запрос (для трассировки в логах)     |
| `middleware.RealIP`   | подменяет `r.RemoteAddr` реальным IP (если за прокси)        |

Запомни — это именно те middleware, которые подключены в `billing-service`. Своё middleware (которое будем писать руками) разберём в Части 7.

---

## ✅ Что должно остаться в голове

- `net/http` — основа. `chi` — удобная обёртка над ней.
- Перед использованием библиотек: `go mod init <name>` + `go get github.com/...`.
- `chi.NewRouter()` создаёт свой mux. В `ListenAndServe` передаём именно его.
- `r.Get / r.Post / r.Put / r.Delete` — регистрация по методу.
- `r.Get("/users/{id}", ...)` + `chi.URLParam(req, "id")` — параметры в пути.
- `r.Route("/api/v1", func(r chi.Router) { ... })` — группа маршрутов с общим префиксом.
- `r.Mount("/path", subRouter)` — прицепить готовый роутер. Так устроен `billing-service`.
- `r.Use(...)` — общие middleware на все роуты группы.

---

## 🛠 Мини-задание

В `playground/server03/main.go` (где мы только что написали `/ping`) добавь:

### 1. Группу `/api/v1`

Внутри неё — три ручки:

- `GET /api/v1/health` → `{"status": "ok"}`
- `GET /api/v1/users/{id}` → возвращает JSON `{"id": 42, "name": "User #42"}`. `id` парсится через `strconv.Atoi`. Если не парсится — `400`.
- `POST /api/v1/users` → принимает JSON `{"name": "..."}`, отвечает `201 Created` с JSON `{"id": 1, "name": "..."}`. `id` пока хардкодим как `1`.

### 2. Подключи middleware

Вверху `main` добавь:

```go
r.Use(middleware.Logger)
r.Use(middleware.Recoverer)
```

Запусти, постучись в ручки и **посмотри в консоль** сервера — увидишь логи всех входящих запросов. Это `middleware.Logger` в действии.

### 3. Проверь, что 405 работает

Сделай `POST /api/v1/health` — должен прийти `405 Method Not Allowed`. **Сам**. Без единой строчки кода с твоей стороны. Это и есть прелесть нормального роутера.

```bash
curl -i -X POST http://localhost:8080/api/v1/health
# HTTP/1.1 405 Method Not Allowed
```

### Бонус

Перенеси все handler-функции из `main.go` в **отдельный файл** `handlers.go` в той же папке. `main.go` оставь чистым: только создание роутера, регистрация и `ListenAndServe`.

Это первый шаг к разделению кода — мы его доведём до ума в Части 3.

---

В следующем уроке — **мини-проект**. Соберём всё, что выучили, в один аккуратный эхо-сервис с несколькими ручками, своим middleware и валидацией. После него Часть 2 закроется.

→ [Урок 2.4. Мини-проект: эхо-сервис](./04-mini-project-echo.md)
