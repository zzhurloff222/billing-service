# Урок 3.4. Модули в `billing-service`

> **Цель урока:** понять, как устроена папка `internal/module/<domain>/` и почему в этом проекте бизнес-логика живёт именно там, а не в отдельной папке `repository/`. К концу урока ты сам напишешь свой первый модуль.

---

## Напоминание из 3.1

В классике у нас было три слоя:

```text
handler  →  service  →  repository
```

В `billing-service` структура чуть другая:

```text
handler  →  service (бутстрап)  →  module/<domain>
```

Что поменялось:

- Появилась папка `internal/module/`.
- В ней — поддиректории по **доменам** (`transaction/`, потенциально `balance/`, `reservation/`).
- Внутри каждого домена живёт **всё, что к нему относится**: типы, бизнес-логика, и (в продвинутых случаях) SQL.

`repository` как отдельной папки — нет. Его «обязанности» (CRUD к БД) живут внутри модуля, рядом с бизнес-логикой.

---

## Зачем так

Когда сервис маленький — классическое деление `handler/service/repository` отлично работает: всё аккуратно. Но когда сервис разрастается, у этого подхода появляются неудобства:

- Чтобы добавить фичу «отмена резерва», тебе нужно лазать по **трём папкам**: добавить SQL в `repository/`, добавить логику в `service/`, добавить ручку в `handler/`. Каждый файл маленький, но связаны они тесно.
- В каждой из этих папок копится по 30 файлов: `repository/user.go`, `repository/order.go`, `repository/payment.go`... Открыл папку — ничего не понятно.
- Связанные вещи живут далеко друг от друга. Чтобы поменять одну штуку — нужно держать в голове сразу три файла.

**Module-стиль** говорит: давай **группировать по доменам**, а не по техническим ролям. В одной папке — всё про этот домен.

```text
internal/
├── handler/         ← HTTP-слой остаётся отдельно (он действительно техника)
├── service/         ← бутстрап (старт, БД, сигналы) — тоже отдельно
└── module/
    ├── transaction/ ← всё про транзакции: типы, логика, SQL
    ├── balance/     ← всё про балансы
    └── reservation/ ← всё про резервы
```

Открыл папку модуля — увидел сразу всё, что есть про этот домен. Как открыть «отдел склада» — там и инструмент, и инструкция, и реестр.

> **Это не единственно верный подход.** Есть проекты, где `repository/` — отдельная папка, и это тоже нормально. Просто в этом проекте мы пишем по-другому. Главное — понимать **зачем**.

---

## Что лежит внутри модуля

Минимальный модуль обычно состоит из 3 файлов:

```text
internal/module/<domain>/
├── struct.go    ← типы и константы домена
├── module.go    ← структура Module и её New(...)
└── methods.go   ← методы — то, что модуль умеет делать
```

В крупных модулях файлов больше — `methods_balance.go`, `methods_history.go` и т.п. Но скелет всегда такой.

### `struct.go` — что в системе **есть**

Здесь — **типы предметной области**. Что такое заказ, какие у него статусы, что такое транзакция, какого она направления.

Открой `internal/module/transaction/struct.go` и посмотри сам:

```1:21:internal/module/transaction/struct.go
package transaction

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
	
}
```

Это «словарь» домена. `Transaction`, `DirectionType`, `TransactionType` — типы, которые потом используются и в `module`, и в `handler`, и в SQL-запросах.

### `module.go` — корень модуля

Главная структура — **сам модуль** — со всеми его зависимостями (БД, конфиг, может быть, другие модули).

Примерно так:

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

Конструктор `New(...)` принимает всё, что модулю нужно для работы, и возвращает готовый `*Module`. Это **единственная** точка создания модуля. Никаких глобальных переменных.

### `methods.go` — что модуль **умеет**

Методы на `*Module` — реальные действия:

```go
package transaction

import (
    "context"
    "fmt"
    "time"
)

func (m *Module) Create(ctx context.Context, userID int64, amount int64, t TransactionType) (*Transaction, error) {
    // ... валидация, проверки ...
    // ... INSERT в БД ...
    // ... вернуть результат ...
}

func (m *Module) ListByUser(ctx context.Context, userID int64) ([]Transaction, error) {
    // ... SELECT из БД ...
}
```

Здесь и **бизнес-правила**, и **SQL-запросы**. В классической схеме это были бы два разных файла, в module-стиле — один.

> **Что-если бизнес-логика разрастётся?** Окей: `methods_balance.go`, `methods_history.go`, `methods_admin.go`. Никто не запрещает.

---

## Простой пример: модуль без БД

Чтобы прочувствовать идею, давай напишем модуль **полностью в памяти**, без всяких БД и `sqlx`. Делаем мини-«кошелёк»: можно положить деньги, можно достать.

Прямо сейчас, в `course/playground/module-demo/`. Не в `billing-service`, а в песочнице.

### Шаг 1. Создаём папку и инициализируем модуль Go

```bash
cd path/to/billing-service/course/playground
mkdir module-demo && cd module-demo
go mod init module-demo
```

### Шаг 2. Структура

```text
module-demo/
├── go.mod
├── main.go
└── internal/
    └── module/
        └── wallet/
            ├── struct.go
            ├── module.go
            └── methods.go
```

### Шаг 3. `struct.go`

```go
// internal/module/wallet/struct.go
package wallet

type Wallet struct {
    Owner   string
    Balance int64
}
```

### Шаг 4. `module.go`

```go
// internal/module/wallet/module.go
package wallet

import "sync"

// Module — простой кошелёк, который держит данные в памяти.
type Module struct {
    mu      sync.Mutex
    wallets map[string]*Wallet
}

func New() *Module {
    return &Module{
        wallets: make(map[string]*Wallet),
    }
}
```

`sync.Mutex` тут потому, что модуль может зваться из разных горутин одновременно (помнишь counter из эхо-сервиса?). Без блокировки данные испортятся.

### Шаг 5. `methods.go`

```go
// internal/module/wallet/methods.go
package wallet

import (
    "errors"
    "fmt"
)

var (
    ErrNotFound        = errors.New("wallet not found")
    ErrInsufficientFunds = errors.New("insufficient funds")
)

func (m *Module) Create(owner string) *Wallet {
    m.mu.Lock()
    defer m.mu.Unlock()

    w := &Wallet{Owner: owner, Balance: 0}
    m.wallets[owner] = w
    return w
}

func (m *Module) Get(owner string) (*Wallet, error) {
    m.mu.Lock()
    defer m.mu.Unlock()

    w, ok := m.wallets[owner]
    if !ok {
        return nil, fmt.Errorf("get wallet %q: %w", owner, ErrNotFound)
    }
    return w, nil
}

func (m *Module) Deposit(owner string, amount int64) error {
    m.mu.Lock()
    defer m.mu.Unlock()

    w, ok := m.wallets[owner]
    if !ok {
        return fmt.Errorf("deposit %q: %w", owner, ErrNotFound)
    }
    w.Balance += amount
    return nil
}

func (m *Module) Withdraw(owner string, amount int64) error {
    m.mu.Lock()
    defer m.mu.Unlock()

    w, ok := m.wallets[owner]
    if !ok {
        return fmt.Errorf("withdraw %q: %w", owner, ErrNotFound)
    }
    if w.Balance < amount {
        return fmt.Errorf("withdraw %q: %w", owner, ErrInsufficientFunds)
    }
    w.Balance -= amount
    return nil
}
```

Что замечаем:

- **Бизнес-правила** (нельзя снять больше, чем есть) — внутри модуля.
- **«Хранилище»** (мапа) — тоже внутри. Технически это и есть «repository», просто без отдельной папки.
- **Доменные ошибки** (`ErrNotFound`, `ErrInsufficientFunds`) — экспортируются, чтобы внешний код мог их различать через `errors.Is`.

### Шаг 6. `main.go`

```go
package main

import (
    "errors"
    "fmt"

    "module-demo/internal/module/wallet"
)

func main() {
    wm := wallet.New()

    wm.Create("Vlad")
    _ = wm.Deposit("Vlad", 100)
    _ = wm.Deposit("Vlad", 50)

    if err := wm.Withdraw("Vlad", 200); err != nil {
        if errors.Is(err, wallet.ErrInsufficientFunds) {
            fmt.Println("oops, not enough funds")
        }
    }

    w, _ := wm.Get("Vlad")
    fmt.Printf("balance: %d\n", w.Balance) // 150
}
```

Запусти `go run .`. Должно вывести:

```text
oops, not enough funds
balance: 150
```

Поздравляю — ты только что **спроектировал и реализовал свой первый модуль** в Go-стиле. Это абсолютно та же конструкция, что мы потом перенесём в `billing-service`.

---

## Как модуль попадает в `Service`

В `billing-service` модули создаются при старте, в `service.New(...)`:

```go
type Service struct {
    conn *sqlx.DB
    mux  *chi.Mux
    // ...

    Transaction *transaction.Module
    Balance     *balance.Module
    // и так далее
}

func New(cfg *config.Config) (*Service, error) {
    srv := &Service{ /* ... */ }

    // ... подключение к БД ...

    srv.Transaction = transaction.New(srv.conn)
    srv.Balance     = balance.New(srv.conn)

    return srv, nil
}
```

После этого `handler` получает доступ к модулям через структуру `Service`. Но как именно — это уже задача следующего урока 3.5 (миграции, sqlx) и 3.6 (полная практика).

---

## Когда модули общаются между собой

Иногда модулю нужно дёрнуть другой модуль. Например, при создании транзакции — обновить баланс пользователя.

Самый простой способ: **внедрить ссылку на нужный модуль через конструктор**.

```go
// в transaction/module.go
type Module struct {
    db      *sqlx.DB
    balance *balance.Module
}

func New(db *sqlx.DB, balance *balance.Module) *Module {
    return &Module{db: db, balance: balance}
}
```

И в `service.New`:

```go
srv.Balance     = balance.New(srv.conn)
srv.Transaction = transaction.New(srv.conn, srv.Balance)
```

⚠️ Внимание: **порядок имеет значение**. Если `transaction` зависит от `balance`, то `balance` создаётся первым. И — никаких циклов: `balance` не должен зависеть от `transaction`, иначе ты получишь циклический импорт (помнишь Часть 3.2?).

Если **обоюдная зависимость действительно нужна** (что бывает редко) — заводят интерфейсы, и общается через них. Но это уже зрелый дизайн, мы до него дорастём.

---

## ✅ Что должно остаться в голове

- В `billing-service` бизнес-логика лежит в `internal/module/<domain>/`, а не в `repository/`.
- Внутри модуля три файла-минимум: `struct.go`, `module.go`, `methods.go`.
- В одном модуле могут быть и **бизнес-правила**, и **SQL** — это нормально для этого стиля.
- Модуль создаётся через **конструктор** `New(...)`. Никаких глобалок.
- Модуль попадает в `service.Service` как поле, а оттуда — в `handler`.
- Модули могут зависеть друг от друга, но **строго в одну сторону** — никаких циклов.

---

## 🛠 Мини-задание

### 1. Допиши `wallet`-модуль

К коду из урока добавь два метода:

- `Transfer(from, to string, amount int64) error` — переводит деньги с одного кошелька на другой. Если у `from` не хватает — ошибка, балансы не трогаем (атомарность!). Если получатель не найден — отдельная ошибка.
- `List() []Wallet` — возвращает все кошельки.

### 2. Подумай над структурой `billing-service`

Без кода — теоретическое упражнение.

В `billing-service` уже есть домен `transaction`. По миграции (загляни в `migrations/00001_initial_schema.sql`) видно, что в системе живут ещё домены: **balances** и **reservations**. Распиши на бумаге для каждого:

- Какие **типы** будут в `struct.go` (`Balance`, `Reservation`...)?
- Какие **методы** разумно держать в этом модуле? Подсказка: метод модуля — это **действие**, например, «списать деньги», «зарезервировать», «подтвердить резерв», «отменить».
- Кто от кого зависит? `transaction` зависит от `balance`? `reservation` зависит от `transaction`?

Это **проектирование**. На этом уровне думают senior-разработчики. И ты сейчас тоже.

### 3. Бонус: организация ошибок

В нашем `wallet` ошибки лежат в `methods.go`. Иногда их выносят в отдельный `errors.go`. Прочитай свой код и реши: **в твоём проекте** так удобнее или нет? Тут нет «правильного» ответа — есть «удобный для тебя».

---

В следующем уроке — то, без чего модуль `balance` нельзя нормально написать: **миграции** (`goose`) и `sqlx` (быстрый и удобный пакет для SQL). После этого мы будем готовы к большой практике в `billing-service`.

→ Урок 3.5. Миграции и sqlx *(скоро)*
