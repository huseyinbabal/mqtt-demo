// 2) The sensor (publisher). Simulates a temperature sensor that publishes
// readings every 2 seconds to "sensors/greenhouse/temperature".
// Uses QoS 1 (at least once) and retain flag so new subscribers immediately
// get the latest reading. Sets a Last Will so the broker notifies others
// if this sensor disconnects unexpectedly.
package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"syscall"
	"time"

	pahomqtt "github.com/eclipse/paho.mqtt.golang"
)

func main() {
	opts := pahomqtt.NewClientOptions().
		AddBroker("tcp://localhost:1883").
		SetClientID("sensor-greenhouse-01").
		SetCleanSession(false).
		SetWill(
			"sensors/greenhouse/status", // topic
			"offline",                   // payload
			1,                           // QoS 1
			true,                        // retain
		)

	opts.SetOnConnectHandler(func(c pahomqtt.Client) {
		log.Println("Sensor connected to broker")
	})

	opts.SetConnectionLostHandler(func(c pahomqtt.Client, err error) {
		log.Printf("Sensor connection lost: %v", err)
	})

	client := pahomqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatal(token.Error())
	}

	// Publish "online" status with retain
	client.Publish("sensors/greenhouse/status", 1, true, "online")

	// Publish temperature readings every 2 seconds.
	// We use a context so the goroutine stops immediately on shutdown
	// — no stray publishes after we decide to quit.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				temp := 20.0 + rand.Float64()*10.0 // 20.0 - 30.0 C
				payload := fmt.Sprintf("%.1f", temp)

				token := client.Publish(
					"sensors/greenhouse/temperature",
					1,    // QoS 1 — at least once
					true, // retain — broker stores the latest value
					payload,
				)
				token.Wait()
				log.Printf("Published: %s C", payload)
			}
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	// Stop the publish loop first, then disconnect cleanly.
	// A clean Disconnect sends a DISCONNECT packet, so the broker
	// does NOT fire the Last Will. To demo LWT, use kill -9 instead
	// — that kills the process instantly with no chance to disconnect,
	// so the broker detects a broken TCP connection and fires the Will.
	log.Println("Sensor shutting down...")
	cancel()
	client.Disconnect(250)
}
