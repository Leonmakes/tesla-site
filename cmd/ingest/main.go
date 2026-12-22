// Command ingest reads local JSON arrays of fictional telemetry events.
// Each file is one SQLite transaction. With no arguments it reads stdin.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/Leonmakes/tesla-site/internal/store"
	"github.com/Leonmakes/tesla-site/internal/storeenv"
	"github.com/Leonmakes/tesla-site/internal/telemetry"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Getenv, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, get func(string) string, files []string, stdin io.Reader, out io.Writer) error {
	binding := storeenv.Binding(get)
	if binding.Issuer == "" || binding.Subject == "" || binding.Vehicle == "" {
		return errors.New("请预设离线私库的车主和车辆标识")
	}
	key, err := storeenv.Key(get("TOKEN_ENCRYPTION_KEY"))
	if err != nil {
		return err
	}
	db, err := storeenv.Open(get, key, binding)
	if err != nil {
		return err
	}
	defer db.Close()
	if len(files) == 0 {
		files = []string{"-"}
	}
	for i, path := range files {
		var n int
		if path == "-" {
			n, err = importBatch(ctx, db, stdin)
		} else {
			f, openErr := os.Open(path)
			if openErr != nil {
				return fmt.Errorf("第 %d 批文件无法打开", i+1)
			}
			n, err = importBatch(ctx, db, f)
			f.Close()
		}
		if err != nil {
			return fmt.Errorf("第 %d 批未写入：%w", i+1, err)
		}
		if _, err = fmt.Fprintf(out, "第 %d 批已处理 %d 条输入事件\n", i+1, n); err != nil {
			return err
		}
	}
	return nil
}

func importBatch(ctx context.Context, db *store.Store, r io.Reader) (int, error) {
	const maxBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return 0, errors.New("无法读取输入")
	}
	if len(data) > maxBytes {
		return 0, errors.New("单批超过 8 MiB，请拆分文件")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var events []telemetry.Event
	if err := dec.Decode(&events); err != nil || events == nil {
		return 0, errors.New("需要包含已知字段的 JSON 事件数组")
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return 0, errors.New("事件数组后存在额外输入")
	}
	if err := db.Ingest(ctx, events); err != nil {
		return 0, errors.New("车辆绑定、事件数据或私库写入校验失败")
	}
	return len(events), nil
}
