# Урок 2.4. Мини-проект: эхо-сервис

> **Цель урока:** собрать всё, что мы выучили в Части 2, в одно настоящее приложение. Не учебный сниппет, а аккуратный сервис с несколькими ручками, своим middleware и валидацией. К концу — у тебя будет первый «свой» бэкенд, который не стыдно показать.

---

## Что строим

Сервис, который умеет «отзеркаливать» данные клиента и ещё пару полезностей. Всё пишем в `course/playground/echo/`.

### API

| Метод | Путь                | Что делает                                                |
| ----- | ------------------- | --------------------------------------------------------- |
| `GET` | `/ping`             | Возвращает `{"status": "ok"}`                             |
| `GET` | `/time`             | Возвращает `{"now": "<RFC3339>"}`                         |
| `GET` | `/echo/{message}`   | Возвращает `{"echo": "<message из URL>"}`                 |
| `POST`| `/echo`             | Принимает JSON `{"message": "..."}`, отвечает `{"echo": "..."}` |
| `GET` | `/stats`            | Возвращает счётчик запросов: `{"total": <N>, "by_path": {"/ping": 5, ...}}` |

### Middleware (свой, руками)

- **`requestLogger`** — логирует каждый входящий запрос: метод, путь, статус, время обработки.
- **`requestCounter`** — считает запросы. Именно его данные отдаёт `/stats`.

Готовое `middleware.Logger` использовать **запрещено** — у нас цель научиться писать свой. После того, как сделаешь — можешь сравнить с готовым.

---

## Структура файлов

```text
playground/echo/
├── go.mod
├── main.go        ← старт сервиса, регистрация маршрутов
├── handlers.go    ← все handler-функции
├── middleware.go  ← наши собственные middleware
└── helpers.go     ← writeJSON / writeError
```

Пять файлов, всё умещается в голове. Это уже «архитектура» в зачаточном виде — в Части 3 разнесём её более серьёзно.

---

## Шаг 1. Подготовка

```bash
cd path/to/billing-service/course/playground
mkdir echo && cd echo

go mod init echo
go get github.com/go-chi/chi/v5
```

В `go.mod` должна появиться зависимость на `chi`.

---

## Шаг 2. Хелперы

Создай `helpers.go`:

```go
package main

import (
    "encoding/json"
    "log"
    "net/http"
)

// writeJSON отправляет любую структуру как JSON со статусом status.
func writeJSON(w http.ResponseWriter, status int, v any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(v); err != nil {
        log.Printf("encode: %v", err)
    }
}

// writeError отправляет JSON-ошибку.
func writeError(w http.ResponseWriter, status int, message string) {
    writeJSON(w, status, map[string]string{"error": message})
}
```

Теперь handler-ы будут в две строки вместо пяти. Этот же приём ты увидишь в любом нормальном Go-проекте.

---

## Шаг 3. Middleware

Создай `middleware.go`:

```go
package main

import (
    "log"
    "net/http"
    "sync"
    "time"
)

// statusRecorder перехватывает статус-код, чтобы залогировать его.
type statusRecorder struct {
    http.ResponseWriter
    status int
}

func (r *statusRecorder) WriteHeader(code int) {
    r.status = code
    r.ResponseWriter.WriteHeader(code)
}

// requestLogger логирует каждый запрос: метод, путь, статус, время.
func requestLogger(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

        next.ServeHTTP(rec, r)

        log.Printf("%s %s %d %s",
            r.Method, r.URL.Path, rec.status, time.Since(start))
    })
}

// requestCounter считает запросы — общее число и по каждому пути.
type counter struct {
    mu      sync.Mutex
    total   int
    byPath  map[string]int
}

func newCounter() *counter {
    return &counter{byPath: make(map[string]int)}
}

func (c *counter) middleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        c.mu.Lock()
        c.total++
        c.byPath[r.URL.Path]++
        c.mu.Unlock()

        next.ServeHTTP(w, r)
    })
}

func (c *counter) snapshot() (int, map[string]int) {
    c.mu.Lock()
    defer c.mu.Unlock()

    copy := make(map[string]int, len(c.byPath))
    for k, v := range c.byPath {
        copy[k] = v
    }
    return c.total, copy
}
```

Что тут важного:

- `func requestLogger(next http.Handler) http.Handler` — вот так пишутся middleware в Go. Это функция, которая принимает следующий handler и возвращает новый, **обёрнутый**. До и после `next.ServeHTTP(...)` можно вставить свою логику.
- `statusRecorder` — обёртка над `http.ResponseWriter`. Нужна, чтобы запомнить код, который handler выставил через `WriteHeader`. Без обёртки мы бы его не увидели.
- `sync.Mutex` — потому что middleware запускается **параллельно** для разных запросов. Без блокировки два горутины могут одновременно изменить `total`, и счётчик начнёт врать. Про горутины подробно — в Части 7, сейчас просто запомни: **если несколько штук одновременно пишут в одно место — нужен `Mutex`**.

---

## Шаг 4. Handlers

Создай `handlers.go`:

```go
package main

import (
    "encoding/json"
    "net/http"
    "time"

    "github.com/go-chi/chi/v5"
)

func pingHandler(w http.ResponseWriter, r *http.Request) {
    writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func timeHandler(w http.ResponseWriter, r *http.Request) {
    writeJSON(w, http.StatusOK, map[string]string{
        "now": time.Now().Format(time.RFC3339),
    })
}

func echoFromPathHandler(w http.ResponseWriter, r *http.Request) {
    msg := chi.URLParam(r, "message")
    writeJSON(w, http.StatusOK, map[string]string{"echo": msg})
}

type echoRequest struct {
    Message string `json:"message"`
}

func echoFromBodyHandler(w http.ResponseWriter, r *http.Request) {
    var req echoRequest
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        writeError(w, http.StatusBadRequest, "invalid json")
        return
    }
    if req.Message == "" {
        writeError(w, http.StatusBadRequest, "message is required")
        return
    }
    writeJSON(w, http.StatusOK, map[string]string{"echo": req.Message})
}

// statsHandler собирается замыканием в main, ему нужен доступ к counter.
func makeStatsHandler(c *counter) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        total, byPath := c.snapshot()
        writeJSON(w, http.StatusOK, map[string]any{
            "total":   total,
            "by_path": byPath,
        })
    }
}
```

Замечание про `makeStatsHandler` — это полезный приём: handler-функция «замыкает» в себе зависимость (`counter`). В Части 3 мы это сделаем красивее через структуры с методами.

---

## Шаг 5. Точка входа — `main.go`

```go
package main

import (
    "log"
    "net/http"

    "github.com/go-chi/chi/v5"
)

func main() {
    cnt := newCounter()

    r := chi.NewRouter()
    r.Use(requestLogger)
    r.Use(cnt.middleware)

    r.Get("/ping", pingHandler)
    r.Get("/time", timeHandler)
    r.Get("/echo/{message}", echoFromPathHandler)
    r.Post("/echo", echoFromBodyHandler)
    r.Get("/stats", makeStatsHandler(cnt))

    log.Println("echo service is starting on :8080")
    if err := http.ListenAndServe(":8080", r); err != nil {
        log.Fatal(err)
    }
}
```

И всё. **Запускаем:**

```bash
go run .
```

Заметь: уже не `go run main.go`, а `go run .` — потому что в папке несколько `.go`-файлов, и Go сам соберёт их все.

---

## Шаг 6. Проверка вживую

Открой второй терминал. Постучи во все ручки:

```bash
curl http://localhost:8080/ping
# {"status":"ok"}

curl http://localhost:8080/time
# {"now":"2026-05-03T16:42:00+03:00"}

curl http://localhost:8080/echo/hello
# {"echo":"hello"}

curl -X POST http://localhost:8080/echo \
  -H "Content-Type: application/json" \
  -d '{"message":"world"}'
# {"echo":"world"}

curl http://localhost:8080/stats
# {"by_path":{"/echo":1,"/echo/hello":1,"/ping":1,"/time":1,"/stats":1},"total":5}
```

В **первом** терминале (где сервер) должны появляться логи каждого запроса:

```text
GET /ping 200 87.2µs
GET /time 200 65.1µs
GET /echo/hello 200 102.3µs
POST /echo 200 174.8µs
GET /stats 200 44.5µs
```

Если всё это получилось — поздравляю, у тебя свой работающий бэкенд-сервис.

---

## Чек-лист самопроверки

Пройдись по списку, прежде чем закрыть проект:

- [ ] В корне проекта есть `go.mod` с зависимостью `github.com/go-chi/chi/v5`.
- [ ] Код разнесён минимум по 4 файлам: `main.go`, `handlers.go`, `middleware.go`, `helpers.go`.
- [ ] Все 5 ручек работают и отвечают **JSON** (а не голым текстом).
- [ ] `POST /echo` без тела или с `"message": ""` возвращает **400** с JSON-ошибкой.
- [ ] `GET /unknown` возвращает **404**.
- [ ] `POST /ping` возвращает **405**.
- [ ] В консоли видны логи каждого запроса (наш `requestLogger`).
- [ ] `/stats` после нескольких запросов показывает корректные числа.

Если хоть один пункт не отмечен — вернись и доведи до ума. Это важнее, чем «по-быстрому проскочить».

---

## Идеи для дополнительного развития (по желанию)

Если хочется ещё поковыряться:

1. **Ограничение длины тела.** Если в `POST /echo` передали слишком длинный `message` (больше 1024 символов) — отвечай `413 Payload Too Large`.
2. **Заголовок `X-Request-ID`.** В middleware генерируй уникальный id (например, через `time.Now().UnixNano()`), клади его в `r.Header` и в лог. Так становится видно, какой именно запрос упал.
3. **Endpoint `/healthz`.** Возвращает `200`, если сервис «живой». Часто используется в Docker и Kubernetes — называется *health check*.
4. **Reset stats.** `POST /stats/reset` обнуляет счётчики. Подумай, чем это отличается от `GET` и почему.

Эти задачки не обязательные, но они **близки к реальному production-коду**. Если осилишь хотя бы две — твой уровень после Части 2 уже выше среднего «новичка».

---

## ✅ Часть 2 завершена

Что ты теперь умеешь:

- Поднимать HTTP-сервер на `net/http` и на `chi`.
- Читать query, заголовки, тело JSON.
- Отдавать JSON со статусом и заголовками.
- Регистрировать маршруты по методам и параметрам пути.
- Подключать готовые middleware и **писать свои**.
- Раскладывать код по файлам так, чтобы в нём было не страшно копаться.

С этим багажом мы готовы открыть `internal/handler/` и `internal/service/` в `billing-service` и начать понимать **архитектуру** настоящего сервиса.

→ Часть 3. Архитектура сервиса *(скоро)*
