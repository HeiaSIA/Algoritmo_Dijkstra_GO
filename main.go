package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"sync"
)

//go:embed index.html
var f embed.FS

// --- ESTRUCTURAS DE DATOS ---
type Nodo struct {
	ID int     `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

type Arista struct {
	Desde int `json:"desde"`
	Hasta int `json:"hasta"`
	Peso  int `json:"peso"`
}

type RutaSegmento struct {
	De int `json:"de"`
	A  int `json:"a"`
}

// Estructuras auxiliares para las respuestas JSON que en Kotlin eran strings directos
type SolicitudArista struct {
	Desde int `json:"desde"`
	Hasta int `json:"hasta"`
}

type SolicitudEdicion struct {
	Desde  int `json:"desde"`
	Hasta  int `json:"hasta"`
	Actual int `json:"actual"`
}

// --- ESTADO GLOBAL DEL GRAFO ---
type GrafoStateType struct {
	Nodos                  []Nodo            `json:"nodos"`
	Aristas                []Arista          `json:"aristas"`
	Modo                   string            `json:"modo"`
	NodoSeleccionado       *int              `json:"nodoSeleccionado"`
	RutaResaltada          []RutaSegmento    `json:"rutaResaltada"`
	Logs                   []string          `json:"logs"`
	SolicitarArista        *SolicitudArista  `json:"solicitarArista"`
	SolicitarEdicionArista *SolicitudEdicion `json:"solicitarEdicionArista"`
	Alert                  *string           `json:"alert"`
}

var state = GrafoStateType{
	Nodos:         []Nodo{},
	Aristas:       []Arista{},
	Modo:          "nodo",
	RutaResaltada: []RutaSegmento{},
	Logs:          []string{"Haz clic en el lienzo para añadir nodos..."},
}

// Mutex para evitar condiciones de carrera en el estado global
var mutex sync.Mutex

func detectarNodo(x, y float64) *int {
	for _, nodo := range state.Nodos {
		dist := math.Sqrt((x-nodo.X)*(x-nodo.X) + (y-nodo.Y)*(y-nodo.Y))
		if dist < 20 {
			id := nodo.ID
			return &id
		}
	}
	return nil
}

func detectarArista(x, y float64) *Arista {
	for _, arista := range state.Aristas {
		var n1, n2 *Nodo
		for i := range state.Nodos {
			if state.Nodos[i].ID == arista.Desde {
				n1 = &state.Nodos[i]
			}
			if state.Nodos[i].ID == arista.Hasta {
				n2 = &state.Nodos[i]
			}
		}

		if n1 != nil && n2 != nil {
			midX := (n1.X + n2.X) / 2
			midY := (n1.Y + n2.Y) / 2
			dist := math.Sqrt((x-midX)*(x-midX) + (y-midY)*(y-midY))
			if dist < 15 { // Margen de tolerancia
				return &arista
			}
		}
	}
	return nil
}

func main() {
	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/api", handleAPI)

	fmt.Println("🌍 ¡Servidor web para Dijkstra iniciado con éxito!")
	fmt.Println("👉 Abre tu navegador e ingresa a: http://localhost:8080")

	err := http.ListenAndServe(":8080", nil)
	if err != nil {
		fmt.Printf("Error al iniciar el servidor: %s\n", err)
	}
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	archivoHtml, err := f.ReadFile("index.html")
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("Error 404: No se encontró index.html en src/resources/"))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=UTF-8")
	w.WriteHeader(http.StatusOK)
	w.Write(archivoHtml)
}

func handleAPI(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	action := query.Get("action")

	mutex.Lock()
	defer mutex.Unlock()

	switch action {
	case "get":
		// Solo retorna estado

	case "cambiarModo":
		state.Modo = query.Get("modo")
		if state.Modo == "" {
			state.Modo = "nodo"
		}
		state.NodoSeleccionado = nil
		state.RutaResaltada = []RutaSegmento{}

		msg := "Editar Pesos (Haz clic en el número de una arista)"
		if state.Modo == "nodo" {
			msg = "Crear Nodos"
		} else if state.Modo == "arista" {
			msg = "Conectar Aristas"
		}
		state.Logs = append(state.Logs, "Cambiado a modo: "+msg)

	case "click":
		x, _ := strconv.ParseFloat(query.Get("x"), 64)
		y, _ := strconv.ParseFloat(query.Get("y"), 64)

		if state.Modo == "nodo" {
			nuevoId := len(state.Nodos)
			state.Nodos = append(state.Nodos, Nodo{ID: nuevoId, X: x, Y: y})
			state.Logs = append(state.Logs, fmt.Sprintf("Nodo %d creado en (%d, %d)", nuevoId, int(x), int(y)))
			state.RutaResaltada = []RutaSegmento{}
		} else if state.Modo == "arista" {
			nodoClickeado := detectarNodo(x, y)
			if nodoClickeado != nil {
				if state.NodoSeleccionado == nil {
					state.NodoSeleccionado = nodoClickeado
					state.Logs = append(state.Logs, fmt.Sprintf("Seleccionado Nodo origen: %d", *nodoClickeado))
				} else {
					if *state.NodoSeleccionado != *nodoClickeado {
						state.SolicitarArista = &SolicitudArista{Desde: *state.NodoSeleccionado, Hasta: *nodoClickeado}
					}
					state.NodoSeleccionado = nil
				}
			}
		} else if state.Modo == "editar" {
			aristaClickeada := detectarArista(x, y)
			if aristaClickeada != nil {
				state.SolicitarEdicionArista = &SolicitudEdicion{
					Desde:  aristaClickeada.Desde,
					Hasta:  aristaClickeada.Hasta,
					Actual: aristaClickeada.Peso,
				}
			}
		}

	case "addArista":
		desde, _ := strconv.Atoi(query.Get("desde"))
		hasta, _ := strconv.Atoi(query.Get("hasta"))
		peso, _ := strconv.Atoi(query.Get("peso"))

		if query.Get("desde") != "" && query.Get("hasta") != "" && peso >= 0 {
			state.Aristas = append(state.Aristas, Arista{Desde: desde, Hasta: hasta, Peso: peso})
			state.Logs = append(state.Logs, fmt.Sprintf("Arista conectada: %d ↔ %d (Peso: %d)", desde, hasta, peso))
			state.RutaResaltada = []RutaSegmento{}
		}

	case "actualizarPeso":
		desde, _ := strconv.Atoi(query.Get("desde"))
		hasta, _ := strconv.Atoi(query.Get("hasta"))
		nuevoPeso, _ := strconv.Atoi(query.Get("peso"))

		if query.Get("desde") != "" && query.Get("hasta") != "" && nuevoPeso >= 0 {
			for i, arista := range state.Aristas {
				if (arista.Desde == desde && arista.Hasta == hasta) || (arista.Desde == hasta && arista.Hasta == desde) {
					state.Aristas[i].Peso = nuevoPeso
					state.Logs = append(state.Logs, fmt.Sprintf("Peso actualizado en arista %d ↔ %d: Nuevo peso = %d", desde, hasta, nuevoPeso))
					state.RutaResaltada = []RutaSegmento{}
					break
				}
			}
		}

	case "eliminar":
		if len(state.Nodos) > 0 {
			ultimoIndex := len(state.Nodos) - 1
			borrado := state.Nodos[ultimoIndex]
			state.Nodos = state.Nodos[:ultimoIndex]

			// Filtrar aristas
			aristasFiltradas := []Arista{}
			for _, arista := range state.Aristas {
				if arista.Desde != borrado.ID && arista.Hasta != borrado.ID {
					aristasFiltradas = append(aristasFiltradas, arista)
				}
			}
			state.Aristas = aristasFiltradas

			state.Logs = append(state.Logs, fmt.Sprintf("Nodo %d eliminado junto con sus conexiones.", borrado.ID))
			state.NodoSeleccionado = nil
			state.RutaResaltada = []RutaSegmento{}
		}

	case "dijkstra":
		origenStr := query.Get("origen")
		destinoStr := query.Get("destino")

		if origenStr != "" && destinoStr != "" {
			origen, _ := strconv.Atoi(origenStr)
			destino, _ := strconv.Atoi(destinoStr)

			oExists, dExists := false, false
			for _, n := range state.Nodos {
				if n.ID == origen {
					oExists = true
				}
				if n.ID == destino {
					dExists = true
				}
			}

			if !oExists || !dExists {
				errMsg := "Uno o ambos IDs de nodo no existen."
				state.Alert = &errMsg
			} else {
				ejecutarDijkstra(origen, destino)
			}
		}
	}

	// Serializar estado a JSON
	jsonData, err := json.Marshal(state)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Limpiar variables de control para la próxima petición
	state.SolicitarArista = nil
	state.SolicitarEdicionArista = nil
	state.Alert = nil

	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(http.StatusOK)
	w.Write(jsonData)
}

func ejecutarDijkstra(origen, destino int) {
	state.Logs = append(state.Logs, fmt.Sprintf("Calculando distancia desde Nodo %d hasta Nodo %d...", origen, destino))

	distancias := make(map[int]float64)
	previos := make(map[int]*int)
	var noVisitados []int

	for _, nodo := range state.Nodos {
		distancias[nodo.ID] = math.Inf(1)
		previos[nodo.ID] = nil
		noVisitados = append(noVisitados, nodo.ID)
	}
	distancias[origen] = 0.0

	for len(noVisitados) > 0 {
		// Ordenar nodos no visitados por distancia
		sort.Slice(noVisitados, func(i, j int) bool {
			return distancias[noVisitados[i]] < distancias[noVisitados[j]]
		})

		actual := noVisitados[0]
		noVisitados = noVisitados[1:]

		if actual == destino || math.IsInf(distancias[actual], 1) {
			break
		}

		// Buscar vecinos
		type Vecino struct {
			ID   int
			Peso int
		}
		var vecinos []Vecino

		for _, arista := range state.Aristas {
			// Comprobar si 'hasta' está en noVisitados
			containsHasta := false
			containsDesde := false
			for _, nv := range noVisitados {
				if nv == arista.Hasta {
					containsHasta = true
				}
				if nv == arista.Desde {
					containsDesde = true
				}
			}

			if arista.Desde == actual && containsHasta {
				vecinos = append(vecinos, Vecino{arista.Hasta, arista.Peso})
			} else if arista.Hasta == actual && containsDesde {
				vecinos = append(vecinos, Vecino{arista.Desde, arista.Peso})
			}
		}

		for _, v := range vecinos {
			caminoAlternativo := distancias[actual] + float64(v.Peso)
			if caminoAlternativo < distancias[v.ID] {
				distancias[v.ID] = caminoAlternativo
				prev := actual
				previos[v.ID] = &prev
			}
		}
	}

	if math.IsInf(distancias[destino], 1) {
		state.Logs = append(state.Logs, fmt.Sprintf("❌ No existe una ruta posible entre Nodo %d y Nodo %d.", origen, destino))
		state.RutaResaltada = []RutaSegmento{}
		return
	}

	// Reconstruir camino
	var camino []int
	u := &destino
	for u != nil {
		// Insertar al inicio
		camino = append([]int{*u}, camino...)
		u = previos[*u]
	}

	state.RutaResaltada = []RutaSegmento{}
	for i := 0; i < len(camino)-1; i++ {
		state.RutaResaltada = append(state.RutaResaltada, RutaSegmento{De: camino[i], A: camino[i+1]})
	}

	// Formatear el string del camino (e.g., "0 ➔ 1 ➔ 2")
	caminoStr := ""
	for i, n := range camino {
		if i > 0 {
			caminoStr += " ➔ "
		}
		caminoStr += strconv.Itoa(n)
	}

	state.Logs = append(state.Logs, "🎉 ¡Ruta encontrada!")
	state.Logs = append(state.Logs, "➡ Camino: "+caminoStr)
	state.Logs = append(state.Logs, fmt.Sprintf("📏 Distancia Total: %d", int(distancias[destino])))
}
