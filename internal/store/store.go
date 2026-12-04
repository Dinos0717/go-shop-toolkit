package store

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// Store 负责落盘。默认用 JSONL + CSV，方便直接被 Excel/Python 消费；
// 需要入库时用 -o csv 导出再导 MySQL/PG 即可。
type Store struct {
	dir string
}

// New 创建存储目录
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建输出目录失败: %w", err)
	}
	return &Store{dir: dir}, nil
}

// SaveJSONL 写入商品 JSONL
func (s *Store) SaveJSONL(name string, products []models.Product) (string, error) {
	path := filepath.Join(s.dir, name+".jsonl")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, p := range products {
		if err := enc.Encode(p); err != nil {
			return "", err
		}
	}
	return path, nil
}

// SaveCSV 导出 CSV（UTF-8 BOM，Excel 直接打开不乱码）
func (s *Store) SaveCSV(name string, products []models.Product) (string, error) {
	path := filepath.Join(s.dir, name+".csv")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	// BOM
	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return "", err
	}
	w := csv.NewWriter(f)
	defer w.Flush()

	header := []string{
		"source", "product_id", "title", "brand", "category", "shop",
		"price", "original_price", "discount_rate", "sales", "sales_30d",
		"reviews", "rating", "stock", "gmv", "score", "flags", "url", "image", "collected_at",
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, p := range products {
		rec := []string{
			p.Source, p.ProductID, p.Title, p.Brand, p.Category, p.Shop,
			strconv.FormatFloat(p.Price, 'f', 2, 64),
			strconv.FormatFloat(p.OriginalPrice, 'f', 2, 64),
			strconv.FormatFloat(p.DiscountRate(), 'f', 3, 64),
			strconv.Itoa(p.Sales),
			strconv.Itoa(p.Sales30d),
			strconv.Itoa(p.Reviews),
			strconv.FormatFloat(p.Rating, 'f', 2, 64),
			strconv.Itoa(p.Stock),
			strconv.FormatFloat(p.GMV(), 'f', 2, 64),
			"",
			"",
			p.URL, p.Image,
			p.CollectedAt.Format(time.RFC3339),
		}
		if err := w.Write(rec); err != nil {
			return "", err
		}
	}
	return path, nil
}

// SaveScoredCSV 导出带爆款分的 CSV
func (s *Store) SaveScoredCSV(name string, scored []models.Scored) (string, error) {
	path := filepath.Join(s.dir, name+"_hot.csv")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return "", err
	}
	w := csv.NewWriter(f)
	defer w.Flush()

	if err := w.Write([]string{
		"rank", "score", "source", "product_id", "title", "brand", "category", "shop",
		"price", "original_price", "discount_rate", "sales", "sales_30d", "reviews",
		"rating", "stock", "gmv", "flags", "advice", "url", "collected_at",
	}); err != nil {
		return "", err
	}
	for i, s := range scored {
		if err := w.Write([]string{
			strconv.Itoa(i + 1),
			strconv.FormatFloat(s.Score, 'f', 1, 64),
			s.Source, s.ProductID, s.Title, s.Brand, s.Category, s.Shop,
			strconv.FormatFloat(s.Price, 'f', 2, 64),
			strconv.FormatFloat(s.OriginalPrice, 'f', 2, 64),
			strconv.FormatFloat(s.DiscountRate(), 'f', 3, 64),
			strconv.Itoa(s.Sales),
			strconv.Itoa(s.Sales30d),
			strconv.Itoa(s.Reviews),
			strconv.FormatFloat(s.Rating, 'f', 2, 64),
			strconv.Itoa(s.Stock),
			strconv.FormatFloat(s.GMV(), 'f', 2, 64),
			joinFlags(s.Flags),
			s.Advice,
			s.URL,
			s.CollectedAt.Format(time.RFC3339),
		}); err != nil {
			return "", err
		}
	}
	return path, nil
}

// SaveScoredJSON 导出带爆款分的 JSON
func (s *Store) SaveScoredJSON(name string, scored []models.Scored) (string, error) {
	path := filepath.Join(s.dir, name+"_hot.json")
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return path, enc.Encode(scored)
}

// LoadHistory 读取历史快照（用于算增速）
func (s *Store) LoadHistory(name string) ([]models.Product, error) {
	path := filepath.Join(s.dir, name+"_history.jsonl")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []models.Product
	dec := json.NewDecoder(f)
	for {
		var p models.Product
		if err := dec.Decode(&p); err != nil {
			break
		}
		out = append(out, p)
	}
	return out, nil
}

// LoadHistoryBefore 读取 minHours 之前的历史快照。
//
// 增速计算必须用「足够早」的快照做基准：一天内反复运行（比如调试时跑了三次）
// 会让两次快照只隔几十分钟，此时把销量增量当成「日增」会严重高估。
// 这里只取距今至少 minHours 的记录，宁可没有增速也不要假增速。
func (s *Store) LoadHistoryBefore(name string, minHours int) ([]models.Product, error) {
	all, err := s.LoadHistory(name)
	if err != nil {
		return nil, err
	}
	if minHours <= 0 {
		return all, nil
	}
	cutoff := time.Now().Add(-time.Duration(minHours) * time.Hour)
	var out []models.Product
	for _, p := range all {
		if p.CollectedAt.Before(cutoff) {
			out = append(out, p)
		}
	}
	return out, nil
}

// AppendHistory 追加历史快照
func (s *Store) AppendHistory(name string, products []models.Product) error {
	path := filepath.Join(s.dir, name+"_history.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, p := range products {
		if err := enc.Encode(p); err != nil {
			return err
		}
	}
	return nil
}

// SortByScore 按分数降序
func SortByScore(items []models.Scored) {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].Score > items[j].Score
	})
}

func joinFlags(flags []string) string {
	out := ""
	for i, f := range flags {
		if i > 0 {
			out += "|"
		}
		out += f
	}
	return out
}
