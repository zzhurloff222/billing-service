# Урок 3.6. Большая практика: список транзакций пользователя

> **Цель урока:** **впервые** руками поменять реальный код `billing-service`. Добавить ручку `GET /users/{user_id}/transactions`, которая берёт данные из настоящей PostgreSQL и возвращает их в JSON. К концу урока у тебя на ручку будет отвечать живой сервис, и ты будешь понимать **каждую** написанную строчку.

---

## Что мы строим

Одна ручка:

```
GET /users/{user_id}/transactions
```

- На вход — `user_id` в URL.
- На выход — JSON-массив транзакций этого пользователя из таблицы `transactions`.
- Если `user_id` не число — `400 Bad Request`.
- Если ошибка БД — `500 Internal Server Error`.
- Если транзакций нет — пустой массив `[]`, а не ошибка.

Маленькая ручка, но **проходит через все слои**, которые мы изучили:

```text
HTTP-запрос
    ↓
chi-роутер (service_route.go)
    ↓
handler.listTransactions
    ↓
transaction.Module.ListByUser
    ↓
sqlx → PostgreSQL
```

---

## План работы

Будем менять / создавать **9 файлов**:

| Шаг | Файл                                              | Что делаем                       |
| --- | ------------------------------------------------- | -------------------------------- |
| 1   | `internal/module/transaction/struct.go`           | дозаполняем `Transaction`        |
| 2   | `internal/module/transaction/module.go`           | создаём (новый файл)             |
| 3   | `internal/module/transaction/methods.go`          | создаём (новый файл)             |
| 4   | `internal/handler/helpers.go`                     | создаём (новый файл)             |
| 5   | `internal/handler/handler.go`                     | добавляем поле в структуру       |
| 6   | `internal/handler/transaction.go`                 | создаём (новый файл, наш handler)|
| 7   | `internal/handler/mount.go`                       | принимаем зависимость + регистр. |
| 8   | `internal/service/service.go`                     | создаём модуль при старте        |
| 9   | `internal/service/service_route.go`               | пробрасываем модуль в `Mount`    |

Идём строго по порядку. На каждом шаге можно запускать `go build ./...` и смотреть ошибки компилятора — они подскажут, если что-то пропустил.

---

## Шаг 1. Заполняем `Transaction`

Открой `internal/module/transaction/struct.go`. Сейчас там пустая структура:

```go
type Transaction struct {

}
```

Заменяем на полноценную, отражающую таблицу `transactions`:

```go
package transaction

import "time"

type DirectionType string

var (
	In  DirectionType = "in"
	Out DirectionType = "out"
)

type TransactionType string

var (
	Credit  TransactionType = "credit"
	Reserve TransactionType = "reserve"
	Confirm TransactionType = "confirm"
	Cancel  TransactionType = "cancel"
)

type Transaction struct {
	ID          int64           `db:"id"          json:"id"`
	UserID      int64           `db:"user_id"     json:"user_id"`
	Type        TransactionType `db:"type"        json:"type"`
	Direction   DirectionType   `db:"direction"   json:"direction"`
	Amount      string          `db:"amount"      json:"amount"`
	Description string          `db:"description" json:"description"`
	ServiceID   *int64          `db:"service_id"  json:"service_id,omitempty"`
	OrderID     *int64          `db:"order_id"    json:"order_id,omitempty"`
	CreatedAt   time.Time       `db:"created_at"  json:"created_at"`
}
```

Разберём подозрительные места.

### Почему `Amount string`, а не `float64`?

Колонка в БД — `DECIMAL(18, 2)`. Это **точное** число с двумя знаками после запятой. Если читать в `float64`, можешь получить классическое:

```go
0.1 + 0.2 == 0.30000000000000004
```

Для денег это **неприемлемо**. Поэтому в реальных проектах берут или специальную библиотеку (`shopspring/decimal`), или хранят как **строку** (`"100.00"`). Мы выбираем строку — для учебных целей этого хватит, и драйвер `lib/pq` сам отдаст значение в формате `"100.00"`.

В Части 7 мы вернёмся и поменяем тип на `decimal.Decimal` — будешь видеть разницу.

### Почему `*int64` для `service_id` и `order_id`?

В БД эти колонки **nullable** — могут быть `NULL` (например, когда транзакция не привязана к заказу). В Go способов отразить `NULL` несколько:

- `sql.NullInt64` — стандартный, но в JSON выглядит **уродливо**: `{"service_id": {"Int64": 0, "Valid": false}}`.
- `*int64` — указатель. Если `NULL` → указатель `nil` → в JSON выйдет `null`. **Чистая** запись.

Берём указатели + добавляем `json:",omitempty"` — чтобы при `nil` поле вообще не появлялось в JSON.

### Почему два тега в одном поле?

```go
ID int64 `db:"id" json:"id"`
```

- Тег `db:"..."` — для `sqlx`. Маппит колонку в БД на поле в Go.
- Тег `json:"..."` — для `encoding/json`. Маппит поле в Go на ключ в JSON.

Это **разные** теги, обработать их хотят **разные** библиотеки. Поэтому пишем оба сразу — структура едет и из БД, и в JSON.

---

## Шаг 2. Создаём `module.go`

Создай файл `internal/module/transaction/module.go`:

```go
package transaction

import "github.com/jmoiron/sqlx"

type Module struct {
	db *sqlx.DB
}

func New(db *sqlx.DB) *Module {
	return &Module{db: db}
}
```

Объяснять тут особо нечего — это ровно та форма, которую мы видели в уроке 3.4. Структура с зависимостью + конструктор. Зависимость — `*sqlx.DB`, потому что модулю нужно ходить в БД.

---

## Шаг 3. Создаём `methods.go`

Создай `internal/module/transaction/methods.go`:

```go
package transaction

import (
	"context"
	"fmt"
)

func (m *Module) ListByUser(ctx context.Context, userID int64) ([]Transaction, error) {
	var txs []Transaction

	err := m.db.SelectContext(ctx, &txs,
		`SELECT id, user_id, type, direction, amount, description, service_id, order_id, created_at
		 FROM transactions
		 WHERE user_id = $1
		 ORDER BY created_at DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("list transactions for user %d: %w", userID, err)
	}

	return txs, nil
}
```

Что важно:

- `ctx context.Context` — проброшен сверху (из handler-а). Если запрос отменят — отменится и SQL.
- `m.db.SelectContext(...)` — это `sqlx`-метод «достать **много** строк». Передаём указатель на слайс — туда положатся все результаты.
- Параметр в SQL — `$1`, значение `userID`. Никаких `fmt.Sprintf`. Помнишь почему? SQL-инъекции.
- `ORDER BY created_at DESC` — самые свежие транзакции наверху списка.
- При ошибке — оборачиваем через `%w` с контекстом. Стиль, который мы видели в `service.go`.
- Если транзакций нет — `txs` останется **пустым слайсом**, ошибки не будет. В JSON это превратится в `[]`. Корректно.

После этого шага — попробуй запустить:

```bash
go build ./...
```

Должно собраться **без ошибок**. Если ошибки — внимательно прочитай и проверь импорты.

---

## Шаг 4. Хелперы для handler

В Части 2 мы уже писали `writeJSON` и `writeError` для эхо-сервиса. Перенесём их и сюда — они нужны на каждом шагу.

Создай `internal/handler/helpers.go`:

```go
package handler

import (
	"encoding/json"
	"net/http"

	log "github.com/sirupsen/logrus"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Warnf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
```

Тут единственное новое — мы используем `logrus` (через `log.Warnf`), как и весь остальной проект, а не стандартный `log`. Так логи будут единообразные.

---

## Шаг 5. Обновляем `handler.go`

Сейчас структура `handler` пустая:

```go
type handler struct {}
```

Нужно положить в неё ссылку на наш модуль, чтобы методы handler-а могли его вызывать:

```go
package handler

import (
	"net/http"

	"billing-service/internal/module/transaction"
)

type handler struct {
	transaction *transaction.Module
}

func (h *handler) ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
```

Изменения:

- Импортируем пакет `transaction` нашего модуля.
- В `handler` появилось поле `transaction *transaction.Module`.
- `ping` тоже привели к стилю — пишет JSON через `writeJSON` (раньше это был самописный `json.NewEncoder`, теперь — общая обёртка).
- Импорт `encoding/json` нам тут больше не нужен — он используется только в `helpers.go`.

> **Не пугайся, если импорт `encoding/json` остался в файле, и редактор подсветил его как unused.** Просто удали его — Go-форматтер так и так удалит при сохранении.

---

## Шаг 6. Создаём `transaction.go` (handler-метод)

Создай `internal/handler/transaction.go`:

```go
package handler

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func (h *handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	userIDStr := chi.URLParam(r, "user_id")

	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "user_id must be an integer")
		return
	}

	txs, err := h.transaction.ListByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions")
		return
	}

	writeJSON(w, http.StatusOK, txs)
}
```

Разбираем по строкам — это **прямо твой первый «настоящий» handler**, его стоит понять полностью.

- `chi.URLParam(r, "user_id")` — достаём параметр из URL вида `/users/42/transactions`. Всегда **строка**.
- `strconv.ParseInt(userIDStr, 10, 64)` — парсим строку в `int64`:
  - `10` — система счисления (десятичная);
  - `64` — размер числа в битах (`int64`).
- Если не парсится — отвечаем `400` с понятным сообщением. Дальше **не идём**.
- `r.Context()` — контекст HTTP-запроса. Прокидываем его в модуль. Если клиент закроет соединение — отменится и SQL.
- `h.transaction.ListByUser(...)` — вызов метода на модуле, который мы написали в шаге 3.
- При ошибке БД — отвечаем `500`, но **деталь ошибки наружу не показываем** (там может быть имя таблицы, кусок SQL — клиенту это знать не обязательно). Реальное сообщение уйдёт в логи через `Recoverer`/наш будущий middleware.
- Успех — `200 OK` с JSON-списком транзакций.

---

## Шаг 7. Обновляем `mount.go`

Сейчас:

```go
func Mount() http.Handler {
	var (
		mux = chi.NewRouter()
		h   = handler{}
	)
	mux.Get("/ping", h.ping)
	return mux
}
```

Меняем на:

```go
package handler

import (
	"net/http"

	"billing-service/internal/module/transaction"

	"github.com/go-chi/chi/v5"
)

func Mount(tx *transaction.Module) http.Handler {
	h := &handler{transaction: tx}

	mux := chi.NewRouter()
	mux.Get("/ping", h.ping)
	mux.Get("/users/{user_id}/transactions", h.listTransactions)

	return mux
}
```

Что поменялось:

- `Mount` теперь принимает **зависимость** — модуль транзакций. Это и есть простой dependency injection «руками»: мы **передаём** зависимости снаружи, а не создаём внутри.
- Структуру `handler` инициализируем через **указатель** (`&handler{...}`) и кладём туда модуль. Указатель — потому что у методов pointer receiver (`func (h *handler) ping(...)`), и так консистентнее.
- Зарегистрировали новый маршрут — `GET /users/{user_id}/transactions`.

---

## Шаг 8. Подключаем модуль в `service.go`

Открой `internal/service/service.go`. Нужно добавить **поле** в структуру и **создать модуль** в конструкторе.

В структуре `Service` добавь поле `transaction`:

```go
type Service struct {
	conn    *sqlx.DB
	mux     *chi.Mux
	signals chan os.Signal
	conf    *config.Config

	transaction *transaction.Module
}
```

И не забудь про импорт сверху:

```go
import (
	// ... всё, что было ...
	"billing-service/internal/module/transaction"
)
```

В функции `New(...)`, после того как `srv.conn` уже точно подключён (и после `srv.conn.Ping()`), создаём модуль. Лучше всего — сразу **после миграций**, перед роутингом:

```go
log.Info("running database migrations...")
if err = migrate.Up(srv.conn.DB); err != nil {
	return nil, fmt.Errorf("migrations: %w", err)
}
log.Info("migrations done")

// ← добавляем сюда:
srv.transaction = transaction.New(srv.conn)

srv.route()
go srv.ping()

return srv, nil
```

Порядок важен:

1. Сначала — БД и миграции (модули могут на них опираться).
2. Потом — модули.
3. Потом — роутер (он будет использовать модули в handler-ах).

---

## Шаг 9. Передаём модуль в `Mount`

Открой `internal/service/service_route.go`:

```go
func (srv *Service) route() {
	srv.mux.Use(chimw.RealIP)
	srv.mux.Use(chimw.RequestID)
	srv.mux.Use(chimw.Recoverer)

	srv.mux.Mount("/", handler.Mount(srv.transaction))
}
```

Единственное изменение — в `Mount(...)` теперь передаём `srv.transaction`. Всё.

Запусти ещё раз:

```bash
go build ./...
```

Если собралось — готов запускать сервис целиком.

---

## Шаг 10. Запуск и проверка

### Поднимаем сервис

```bash
make run
```

В логах должно появиться:

```text
running database migrations...
migrations done
HTTP server listening on :8080
```

### Создаём тестовые данные

В таблице `transactions` пока пусто. Зайди в БД (PostgreSQL поднят рядом с сервисом):

```bash
docker exec -it billing-service-postgres-1 psql -U billing -d billing
```

И вставь несколько строк:

```sql
INSERT INTO transactions (user_id, type, direction, amount, description) VALUES
  (1, 'credit',  'in',  100.00, 'first deposit'),
  (1, 'reserve', 'out', 30.00,  'reserved for order #1'),
  (1, 'confirm', 'out', 30.00,  'confirmed reservation'),
  (2, 'credit',  'in',  500.00, 'big deposit');
```

Выйди из `psql` через `\q`.

### Стучимся в ручку

```bash
curl -s http://localhost:8080/users/1/transactions | jq
```

Если установлен `jq` — увидишь красиво отформатированный JSON. Без него — голый JSON одной строкой, тоже годится.

Ожидаемый ответ:

```json
[
  {
    "id": 3,
    "user_id": 1,
    "type": "confirm",
    "direction": "out",
    "amount": "30.00",
    "description": "confirmed reservation",
    "created_at": "2026-05-03T..."
  },
  {
    "id": 2,
    "user_id": 1,
    "type": "reserve",
    "direction": "out",
    "amount": "30.00",
    "description": "reserved for order #1",
    "created_at": "2026-05-03T..."
  },
  {
    "id": 1,
    "user_id": 1,
    "type": "credit",
    "direction": "in",
    "amount": "100.00",
    "description": "first deposit",
    "created_at": "2026-05-03T..."
  }
]
```

🎉 **Это тот самый момент.** У тебя живой сервис, который ходит в реальную БД и возвращает осмысленный JSON. Каждая строчка от роутинга до SELECT-а написана **тобой**.

### Кейсы для проверки

```bash
# Несуществующий пользователь — пустой массив (не ошибка)
curl -s http://localhost:8080/users/999/transactions
# []

# Кривой user_id — 400
curl -i http://localhost:8080/users/abc/transactions
# HTTP/1.1 400 Bad Request
# {"error":"user_id must be an integer"}

# Пользователь, у которого 1 транзакция
curl -s http://localhost:8080/users/2/transactions
# [{"id":4,"user_id":2,...}]

# Старая ручка тоже работает
curl -s http://localhost:8080/ping
# {"status":"ok"}
```

---

## ✅ Чек-лист самопроверки

Пройдись по списку перед тем, как закрыть задачу:

- [ ] `go build ./...` собирается без ошибок.
- [ ] `make run` стартует, миграции прокатываются, сервис висит на `:8080`.
- [ ] Структура `Transaction` имеет **9 полей**, все с тегами `db` и `json`.
- [ ] Файлы `module.go` и `methods.go` лежат в `internal/module/transaction/`.
- [ ] Файл `transaction.go` лежит в `internal/handler/`.
- [ ] В `service.go` появилось поле `transaction`, в `New(...)` — `srv.transaction = transaction.New(srv.conn)`.
- [ ] В `service_route.go` `Mount` получает `srv.transaction`.
- [ ] `GET /users/1/transactions` отвечает массивом транзакций.
- [ ] `GET /users/abc/transactions` отвечает `400` с JSON.
- [ ] `GET /users/999/transactions` отвечает `[]`.
- [ ] Старый `/ping` всё ещё работает.

Если всё отмечено — **поздравляю, ты только что добавил настоящую фичу в настоящий бэкенд-сервис.**

---

## 🛠 Дополнительные задания (по желанию)

Если хочется ещё:

### 1. Лимит и оффсет

Сделай так, чтобы ручка принимала query-параметры `limit` и `offset`:

```
GET /users/1/transactions?limit=10&offset=20
```

Это «пагинация» — стандартный приём, чтобы не возвращать клиенту тысячи строк за один запрос. Подсказка: модифицируй SQL-запрос (`LIMIT $2 OFFSET $3`) и handler (`r.URL.Query().Get("limit")` + `strconv.Atoi`).

### 2. Фильтр по типу

Добавь фильтр:

```
GET /users/1/transactions?type=credit
```

Если `type` не передан — отдаём все. Если передан — фильтруем в SQL по нему. Подсказка: SQL можно собирать условно, либо пользоваться приёмом `WHERE ... AND ($N::text IS NULL OR type = $N)`.

### 3. Получение одной транзакции

Добавь ручку:

```
GET /users/{user_id}/transactions/{id}
```

- Если транзакция найдена — отдаём её JSON.
- Если нет — отдаём `404` с осмысленным сообщением.

В модуле понадобится метод `GetByID(ctx, userID, id) (Transaction, error)` через `m.db.GetContext(...)`. И отдельная обработка `errors.Is(err, sql.ErrNoRows)` — мы это разбирали в 3.5.

### 4. Тесты

Если хочется — попробуй написать простой тест на handler. Это уже выходит на территорию Части 8, но если нравится — никто не запретит.

---

## 🎉 Часть 3 завершена

Что ты теперь умеешь:

- **Понимать архитектуру** настоящего сервиса: handler → service → module.
- **Читать и писать миграции** для PostgreSQL и подключать их через `goose` + `embed`.
- **Работать с БД** через `sqlx`: `Get`, `Select`, контексты, теги.
- **Собирать модули** в Go-стиле: типы + конструктор + методы — всё в одной папке.
- **Связывать слои воедино** через dependency injection «руками».
- **Защищать API** от типовых ошибок: SQL-инъекций, кривого ввода, неправильных статус-кодов.

Это уже больше, чем средний бэкенд-разработчик-стажёр. Серьёзно.

В следующих частях:

- **Часть 4** — конфиги: разбираем, как `cmd/billing/action/action.go` собирает всё через `urfave/cli` и переменные окружения.
- **Часть 5** — глубже про БД: транзакции, индексы, сложные запросы.
- **Часть 6** — надёжность: логи, middleware своими руками, graceful shutdown.
- **Часть 7** — тесты с подменой модуля через интерфейс.
- **Часть 8** — Docker и CI/CD.
- **Финал** — сидишь и читаешь весь `billing-service` от корки до корки. Без помощи.

→ Часть 4. Конфигурация *(скоро)*
