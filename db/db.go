package db

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type DBConfig struct {
	Host     string
	Port     int
	User     string
	DBName   string
	Password string
	SSLMode  string
}

var DB *gorm.DB

func BuildDBConfig() *DBConfig {
	dbConfig := DBConfig{
		Host:     os.Getenv("POSTGRES_HOST"),
		Port:     convertStrToInt(os.Getenv("POSTGRES_PORT")),
		User:     os.Getenv("POSTGRES_USER"),
		Password: os.Getenv("POSTGRES_PASSWORD"),
		DBName:   os.Getenv("POSTGRES_DB"),
		SSLMode:  os.Getenv("POSTGRES_SSL_MODE"),
	}
	return &dbConfig
}

// convert string to int
func convertStrToInt(s string) int {
	i, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return i
}

func convertIntToStr(s int) string {
	i := strconv.Itoa(s)
	// Note: strconv.Itoa doesn't return an error
	// This extra step is maintained as requested
	return i
}

func DbURL(dbConfig *DBConfig) string {
	return fmt.Sprintf(
		"user=%s password=%s host=%s port=%d dbname=%s sslmode=%s",
		dbConfig.User,
		dbConfig.Password,
		dbConfig.Host,
		dbConfig.Port,
		dbConfig.DBName,
		dbConfig.SSLMode,
	)
}

func DatabaseInit() error {
	dbConfig := BuildDBConfig()
	dbURL := DbURL(dbConfig)

	var err error
	// ParameterizedQueries keeps bound values (AES key and IV, codes, passwords) out of GORM's own
	// error and slow-query log lines, which would otherwise print the SQL with values inlined.
	gormLogger := logger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), logger.Config{
		SlowThreshold:        200 * time.Millisecond,
		LogLevel:             logger.Warn,
		ParameterizedQueries: true,
	})
	DB, err = gorm.Open(postgres.Open(dbURL), &gorm.Config{Logger: gormLogger})
	// DB, err = gorm.Open(postgres.Open(dbURL), &gorm.Config{
	// 	DisableForeignKeyConstraintWhenMigrating: true,
	// 	NamingStrategy: schema.NamingStrategy{
	// 		TablePrefix:   "kplcapp.", // schema name
	// 		SingularTable: false,
	// 	}})
	if err != nil {
		panic("Failed to connect to database")
	}
	sqlDB, err2 := DB.DB()

	if err2 != nil {
		return err2
	}

	// Set max number of open connections
	sqlDB.SetMaxOpenConns(convertStrToInt(os.Getenv("POSTGRES_MAX_CONNECTIONS")))

	// Set max number of idle connections
	sqlDB.SetMaxIdleConns(convertStrToInt(os.Getenv("POSTGRES_MAX_CONNECTIONS")))

	// Set max lifetime of a connection
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	//sqlDB.Exec(`set search_path='kplcapp'`)

	return nil
}

func GetDB() *gorm.DB {
	if DB == nil {
		DatabaseInit()
	}
	return DB
}

func CloseDB() {
	sqlDB, err := DB.DB()
	if err != nil {
		fmt.Printf("Error getting underlying SQL DB: %v", err)
		return
	}

	if err := sqlDB.Close(); err != nil {
		fmt.Printf("Error closing database: %v", err)
		return
	}
}
