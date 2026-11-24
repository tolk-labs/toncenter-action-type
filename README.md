# toncenter-action-type

Генерирует отдельный JSON Schema файл для `details` каждого поддерживаемого
Action из локального `ton-indexer`.

## Структура

- `main.go` — точка входа.
- `internal/app/run.go` — аргументы командной строки и вывод.
- `internal/actions/actions.go` — получение названий Actions из `ton-indexer`.
- `internal/actions/details.go` — определение типа `details` через `ParseRawAction`.
- `internal/actions/schema.go` — генерация JSON Schema через `invopop/jsonschema`.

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

Создаётся каталог `schemas/` и по одному файлу `<action>.schema.json`:

```text
schemas/
  jetton_transfer.schema.json
  ton_transfer.schema.json
  unknown.schema.json
  ...
```

Другой каталог можно указать флагом `-output`:

```sh
go run . -output /path/to/schemas
```

Повторный запуск перезаписывает соответствующие файлы схем. В текущей
версии создаются 94 файла. `coffee_mev_protect_failed_swap` объявлен
в списке типов, но не поддерживается парсером: он пропускается с сообщением
в stderr. `unknown` поддерживается и получает схему пустого объекта.

## JSON Schema

Программа передаёт все ключи `models.ActionTypeShortcuts` в
`ExpandActionTypeShortcuts`, которая раскрывает группы и версии и убирает
дубли. Обрабатываются все группы, включая те, которые не входят в `latest`.
Для каждого названия вызывается `ParseRawAction` с `RawAction{Type: name}`.
Через reflection определяется тип полученного `details`.

Используется JSON Schema Draft 2020-12. Библиотека `invopop/jsonschema`
извлекает поля, JSON-имена, вложенные структуры и обязательность полей.
`omitempty` исключает поле из `required`. Указатели, срезы и карты допускают
`null`, в том числе у необязательных полей. Для типов TON с собственным
`MarshalJSON` заданы строковые схемы (например, для `OpcodeType`).

Генерируется схема только `details`, без общих полей `Action`.
Генерация использует основной вариант для пустого `RawAction`, заполненного
только названием. Другие варианты, зависящие от данных, пока не извлекаются:
например, `jetton_swap` для Tonco и DeDust v2 использует другой тип `details`.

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
