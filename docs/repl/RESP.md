# RESP — Khai báo serialize/deserialize của Redis trước khi làm replication

## 1. Mục tiêu của file này

Trước khi triển khai phần replication (REPLICAOF, PSYNC, truyền RDB, ...), bạn phải khai báo rõ cách **serialize (encode)** và **deserialize (decode)** giao thức RESP của Redis.

Mọi lệnh Redis và mọi phản hồi từ server đều đi trên kết nối TCP dưới dạng các khung RESP. Nếu phần này chưa ổn định, các stage sau (đặc biệt là repl) sẽ rất khó debug vì bạn không biết được điểm sai nằm ở giao thức hay ở logic replication.

File này hướng dẫn:

* RESP là gì và các phiên bản cần biết.
* Các kiểu dữ liệu RESP2 (bắt buộc khai báo trước) và các kiểu mở rộng của RESP3.
* Cấu trúc một khung RESP (frame) và ví dụ bytes thực tế.
* Cách khai báo kiểu dữ liệu và hàm mã hóa/giải mã bằng Go (skeleton nhỏ, không phải full solution).
* Luồng đọc/ghi trên `net.Conn`.
* Checklist cần đạt trước khi sang phần repl.

---

## 2. RESP là gì

**RESP** = *REdis Serialization Protocol*. Là giao thức text-based, đơn giản, dùng `\r\n` (CRLF) để kết thúc mỗi dòng / mỗi khung.

Tài liệu chính thức: [Redis Serialization Protocol (RESP) spec](https://redis.io/docs/latest/develop/reference/protocol-spec/) và [Redis command reference](https://redis.io/commands/).

Mỗi giá trị RESP bắt đầu bằng **1 byte type prefix**, tiếp theo là payload, rồi kết thúc bằng `\r\n`.

### Phiên bản cần quan tâm

| Phiên bản | Dùng cho | Ghi chú cho bài này |
|-----------|----------|---------------------|
| RESP2 | PING, SET, GET, ... (các stage đầu) | Triển khai và lock ở RESP2 trước, ổn định rồi mới mở rộng. |
| RESP3 | Chức năng cao cấp, ví dụ `HELLO`, một số luồng replication | Có thể gặp trong repl sau này, nhưng đừng bắt đầu bằng RESP3. |

**Khuyến nghị:** Khoá cứng ở RESP2 cho đến khi hết stage cơ bản. Nếu sau này cần RESP3, hãy mở rộng từ skeleton RESP2 thay vì viết lại từ đầu.

---

## 3. Các kiểu dữ liệu RESP2 (khai báo trước)

Dưới đây là 5 kiểu bắt buộc phải biết. Bảng liệt kê prefix, tên, ý nghĩa và ví dụ bytes thật.

| Prefix | Kiểu | Ý nghĩa | Ví dụ bytes |
|--------|------|---------|-------------|
| `+` | Simple String | Thông báo thành công ngắn, ví dụ `OK` | `+OK\r\n` |
| `-` | Error | Lỗi từ server | `-ERR unknown command\r\n` |
| `:` | Integer | Số nguyên (có thể âm) | `:1\r\n`, `:-5\r\n` |
| `$` | Bulk String | Chuỗi nhị phân có độ dài rõ ràng | `$6\r\nfoobar\r\n` |
| `*` | Array | Mảng các giá trị RESP (lồng nhau được) | `*2\r\n$3\r\nfoo\r\n$3\r\nbar\r\n` |

### Ví dụ quan trọng

Lệnh `SET foo bar` từ client về server:

```
*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n
```

Giải thích: mảng 3 phần tử, mỗi phần tử là bulk string độ dài 3 (`SET`, `foo`, `bar`).

Phản hồi thành công của `SET`:

```
+OK\r\n
```

Bulk string rỗng / null (ví dụ `GET` key không tồn tại):

```
$-1\r\n
```

Lưu ý: khi thấy `$-1`, **không** đọc thêm payload bytes, chỉ trả về giá trị null.

### Các kiểu mở rộng của RESP3 (biết để không bị ngạc nhiên sau này)

Bạn không cần triển khai ngay, nhưng nên biết prefix tồn tại:

| Prefix | Kiểu | Ví dụ |
|--------|------|-------|
| `_` | Null | `_\r\n` |
| `#` | Boolean | `#t\r\n` / `#f\r\n` |
| `,` | Double | `,1.5\r\n` |
| `(` | Big Number | `(12345678901234567890\r\n` |
| `!` | Bulk Error | `!<len>\r\n<error>\r\n` |
| `=` | Verbatim String | `=15\r\ntxt:hello world\r\n` |
| `%` | Map | `%2\r\n+key1\r\n+val1\r\n...` |
| `~` | Set | `~2\r\n+a\r\n+b\r\n` |
| `>` | Push | `>2\r\n+msg1\r\n+msg2\r\n` |

---

## 4. Cấu trúc một khung RESP

Quy tắc chung:

```
<type_prefix><payload>\r\n
```

* **Simple String / Error / Integer:** payload là text ngay sau prefix, kết thúc tại `\r\n`.
* **Bulk String:** `$<length>\r\n` rồi chính xác `<length>` bytes payload, rồi `\r\n`.
* **Array:** `*<count>\r\n` rồi `<count>` khung RESP tiếp theo (mỗi phần tử tự là một khung độc lập, có thể lồng array trong array).

Ví dụ array lồng nhau:

```
*2\r\n*2\r\n$1\r\na\r\n$1\r\nb\r\n$1\r\nc\r\n
```

---

## 5. Cách khai báo bằng Go (skeleton)

Repo của bạn dùng module `github.com/codecrafters-io/redis-starter-go`, Go 1.27, entry point `app/main.go`. Dưới đây là skeleton nhỏ để bạn khai báo kiểu RESP và các hàm mã hóa/giải mã cơ bản. Các hàm này chỉ mục đích minh họa khái niệm — bạn tự mở rộng cho đầy đủ khi viết code thật.

Các package Go liên quan: [`bufio`](https://pkg.go.dev/bufio), [`io`](https://pkg.go.dev/io), [`net`](https://pkg.go.dev/net), [`strconv`](https://pkg.go.dev/strconv).

```go
package resp

import (
    "bufio"
    "fmt"
    "io"
    "net"
    "strconv"
    "strings"
)

// RespType là 1 byte prefix của một giá trị RESP.
type RespType byte

const (
    RespSimpleString RespType = '+'
    RespError        RespType = '-'
    RespInteger      RespType = ':'
    RespBulkString   RespType = '$'
    RespArray        RespType = '*'
)

// RespValue đại diện cho một giá trị RESP đã giải mã.
type RespValue struct {
    Typ   RespType
    Str   string     // dùng cho Simple String, Error, Bulk String
    Num   int64      // dùng cho Integer
    Bulk  []byte     // raw bytes của Bulk String
    Array []*RespValue
}
```

### Ghi một Simple String

```go
func writeSimpleString(conn net.Conn, s string) error {
    _, err := conn.Write([]byte("+" + s + "\r\n"))
    return err
}
```

### Đọc một dòng kết thúc bằng \r\n

Dùng `bufio.Reader` trên `net.Conn`, đọc đến ký tự `\n`, rồi cắt bỏ `\r\n`:

```go
func readLine(reader *bufio.Reader) (string, error) {
    line, err := reader.ReadString('\n')
    if err != nil {
        return "", err
    }
    return strings.TrimRight(line, "\r\n"), nil
}
```

### Giải mã một giá trị RESP (skeleton)

```go
func parseRespValue(reader *bufio.Reader) (*RespValue, error) {
    typeByte, err := reader.ReadByte()
    if err != nil {
        return nil, err
    }

    switch RespType(typeByte) {
    case RespSimpleString, RespError:
        line, err := readLine(reader)
        if err != nil {
            return nil, err
        }
        return &RespValue{Typ: RespType(typeByte), Str: line}, nil

    case RespInteger:
        line, err := readLine(reader)
        if err != nil {
            return nil, err
        }
        num, err := strconv.ParseInt(line, 10, 64)
        if err != nil {
            return nil, err
        }
        return &RespValue{Typ: RespInteger, Num: num}, nil

    case RespBulkString:
        line, err := readLine(reader)
        if err != nil {
            return nil, err
        }
        length, err := strconv.Atoi(line)
        if err != nil {
            return nil, err
        }
        if length == -1 {
            return &RespValue{Typ: RespBulkString}, nil // null bulk string
        }
        data := make([]byte, length)
        if _, err := io.ReadFull(reader, data); err != nil {
            return nil, err
        }
        // Đọc bỏ ký tự \r\n sau payload bulk string.
        if _, err := readLine(reader); err != nil {
            return nil, err
        }
        return &RespValue{Typ: RespBulkString, Bulk: data, Str: string(data)}, nil

    case RespArray:
        line, err := readLine(reader)
        if err != nil {
            return nil, err
        }
        count, err := strconv.Atoi(line)
        if err != nil {
            return nil, err
        }
        arr := make([]*RespValue, count)
        for i := 0; i < count; i++ {
            child, err := parseRespValue(reader)
            if err != nil {
                return nil, err
            }
            arr[i] = child
        }
        return &RespValue{Typ: RespArray, Array: arr}, nil

    default:
        return nil, fmt.Errorf("unknown RESP type: %c", typeByte)
    }
}
```

### Ghi một Bulk String về client

```go
func writeBulkString(conn net.Conn, s string) error {
    _, err := conn.Write([]byte("$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n"))
    return err
}
```

### Ghi một Array (ví dụ phản hồi PONG)

```go
func writePong(conn net.Conn) error {
    _, err := conn.Write([]byte("*1\r\n$4\r\nPONG\r\n"))
    return err
}
```

---

## 6. Luồng hoạt động trên kết nối TCP

### Server deserialize (đọc từ client)

1. Goroutine (hoặc loop) chấp nhận kết nối bằng `net.Listen("tcp", "0.0.0.0:6379")` và `Accept()`.
2. Mỗi kết nối được gói trong `bufio.NewReader(conn)` (đọc) và `bufio.NewWriter(conn)` (ghi).
3. Đọc 1 byte để biết type prefix.
4. Dựa vào prefix, gọi hàm đọc payload tương ứng (dùng `io.ReadFull` cho bulk string để đảm bảo đọc đúng số byte).
5. Nếu là array, đệ quy đọc từng phần tử.
6. Trả về `*RespValue` (hoặc chuyển sang cấu trúc lệnh nội bộ của bạn).

### Server serialize (ghi về client)

1. Xây dựng `*RespValue` từ kết quả xử lý lệnh.
2. Ghi type prefix + payload + `\r\n` vào `net.Conn` (hoặc flush qua `bufio.Writer`).
3. Nếu dùng `bufio.Writer`, nhớ gọi `Flush()` sau mỗi phản hồi để dữ liệu thực sự gửi về client.

---

## 7. Lưu ý tránh sai lầm thường gặp

* **Luôn dùng `\r\n`**, không chỉ `\n`. Redis kiểm tra chính xác CRLF.
* **Bulk string null là `$-1\r\n`**: đọc prefix `$`, thấy `-1`, trả về null, **không** đọc thêm bytes payload.
* **Integer có thể âm**, ví dụ `:-5\r\n`.
* **Không tự ý thay đổi prefix**, ví dụ không ghi `+PONG\r\n` thành `PONG\r\n`.
* **Mỗi kết nối có reader và writer riêng**. Chia sẻ reader giữa nhiều goroutine sẽ gây đọc trộn bytes.
* Nếu dùng `bufio.Writer`, nhớ `Flush()`; không thì phản hồi có thể kẹt trong buffer và client không nhận được.

---

## 8. Checklist trước khi sang phần Replication

Chỉ bắt đầu repl khi tất cả các mục sau đều đáp:

- [ ] Hàm đọc 1 khung RESP từ `net.Conn` hoạt động đúng với `PING`, `SET`, `GET`.
- [ ] `PING` trả về `+PONG\r\n` (hoặc `+OK\r\n` tùy thiết kế của bạn).
- [ ] `SET key value` được parse thành mảng 3 bulk string.
- [ ] `GET key` trả về bulk string đúng value, hoặc `$-1\r\n` khi key không tồn tại.
- [ ] Ghi lỗi đúng định dạng `-ERR <message>\r\n`.
- [ ] Thử nghiệm bằng `redis-cli` hoặc `telnet localhost 6379` và quan sát bytes đi lại.
- [ ] Xử lý được bulk string nhị phân (chứa khoảng trắng, ký tự đặc biệt) mà không bị truncate.

---

## 9. Tài liệu tham khảo

* [Redis Serialization Protocol (RESP) spec](https://redis.io/docs/latest/develop/reference/protocol-spec/) — spec chính thức của RESP2 và RESP3.
* [Redis command reference](https://redis.io/commands/) — danh sách và định dạng các lệnh Redis.
* [Codecrafters "Build Your Own Redis" challenge](https://codecrafters.io/challenges/redis) — bài challenge gốc.
* [Go `bufio` package](https://pkg.go.dev/bufio) — đọc/ghi buffered trên `net.Conn`.
* [Go `io` package](https://pkg.go.dev/io) — `io.ReadFull` để đọc chính xác số byte bulk string.
* [Go `net` package](https://pkg.go.dev/net) — `net.Listen`, `net.Conn` cho kết nối TCP.
* [Go `strconv` package](https://pkg.go.dev/strconv) — chuyển đổi số nguyên ↔ chuỗi.

## 10. Tiếp bước sau khi file này ổn định

Khi phần serialize/deserialize RESP đã stable, bạn có thể mở rộng sang:

1. `REPLICAOF <host> <port>` — trở thành replica của một master.
2. Handshake replication (`PING`, `REPLCONF`, `PSYNC` / `SYNC`).
3. Nhận file RDB từ master và nạp vào bộ nhớ.
4. Truyền tiếp các lệnh ghi từ master về replica qua kết nối replication.

Tất cả các bước trên vẫn đi trên cùng lớp RESP mà bạn vừa khai báo ở file này.
