# toncenter-action-type

Выводит названия Actions и Go-типы их `details` из локального `ton-indexer`.

## Структура

- `main.go` — точка входа и вывод списка.
- `internal/actions/actions.go` — получение названий Actions из `ton-indexer`.
- `internal/actions/details.go` — определение типа `details` через `ParseRawAction`.

## Требования

Go 1.27.4 или новее и GNU Make.

Модуль `ton-index-go` подключён через `replace` в `go.mod` к
`../../toncenter/ton-indexer/ton-index-go`. При другом расположении
репозитория нужно изменить этот путь.

## Запуск

```sh
make run
```

Или напрямую:

```sh
go run .
```

Программа импортирует пакет `models` из `ton-index-go` и передаёт все ключи
`ActionTypeShortcuts` в `ExpandActionTypeShortcuts`. Эта функция раскрывает
группы и версии и убирает дубли. Для каждого названия вызывается
`ParseRawAction` с `RawAction{Type: name}`. Через reflection определяется
тип полученного `details`; указатель снимается. Результат сортируется
по названию Action:

```text
jetton_transfer → models.ActionDetailsJettonTransfer
ton_transfer → models.ActionDetailsTonTransfer
unknown → struct {}
```

Выводятся Actions из всех групп, включая те, которые не входят в `latest`.
Если название не поддерживается парсером, справа выводится
`unsupported action type`. `unknown` поддерживается и имеет пустой `details`.

Вывод показывает тип для пустого `RawAction`, заполненного только названием.
Другие варианты, зависящие от данных, пока не извлекаются: например,
`jetton_swap` для Tonco и DeDust v2 использует другой тип `details`.
Поля структур пока не извлекаются.

## Сборка

```sh
make build
./bin/toncenter-action-type
```

Команда `make` без аргументов также собирает проект.

## Проверка

```sh
make check
```

Для отдельных проверок: `make test` и `make vet`.

`make fmt` форматирует код, а `make clean` удаляет собранный бинарный файл.

## Лицензия

Проект распространяется под лицензией [MIT](LICENSE).
