package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"
)

// Ensures gofmt doesn't remove the "fmt" import in stage 1 (feel free to remove this!)
var _ = fmt.Print

func main() {
	for {
		fmt.Print("$ ")
		command, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			log.Fatalf("failed to parse the input command: %v", err)
			os.Exit(1)
		}
		command = strings.ReplaceAll(command, "\n", "")
		if command == "exit" {
			os.Exit(0)
		}
		if strings.Contains(command, "echo") {
			fmt.Println(strings.ReplaceAll(command, "echo ", ""))
			continue
		}
		fmt.Printf("%s: command not found\n", command)
	}
}
