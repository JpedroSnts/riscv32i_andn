package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"riscv/cpu"
	"riscv/programas"
	"riscv/simulador"
	"riscv/video"
)

//go:embed index.html app.js styles.css
var assets embed.FS

type servidor struct {
	mu         sync.Mutex
	sim        *simulador.Simulador
	nome       string
	passos     int
	executando bool
}

type respostaEstado struct {
	Programa        string     `json:"programa"`
	PC              uint32     `json:"pc"`
	Parou           bool       `json:"parou"`
	EmTratamento    bool       `json:"emTratamento"`
	PCSalvo         uint32     `json:"pcSalvo"`
	Passos          int        `json:"passos"`
	Executando      bool       `json:"executando"`
	Registradores   [32]uint32 `json:"registradores"`
	CacheHits       int        `json:"cacheHits"`
	CacheMisses     int        `json:"cacheMisses"`
	Tela            string     `json:"tela"`
	LinhaBarramento string     `json:"linhaBarramento"`
	Erro            string     `json:"erro,omitempty"`
}

func novoSimulador(nome string, programa []uint32) (*simulador.Simulador, error) {
	sim, err := simulador.Novo(programa)
	if err != nil {
		return nil, err
	}
	if nome == "interrupcao" {
		if err := sim.Mapa.Load(cpu.VetorInterrupcao, programas.InterrupcaoRotina); err != nil {
			return nil, err
		}
	}
	return sim, nil
}

func interpretarPrograma(hex string) ([]uint32, error) {
	var palavras []uint32
	scanner := bufio.NewScanner(strings.NewReader(hex))
	for scanner.Scan() {
		linha := strings.TrimSpace(strings.Split(scanner.Text(), "//")[0])
		if linha == "" {
			continue
		}
		x, err := strconv.ParseUint(linha, 16, 32)
		if err != nil {
			return nil, fmt.Errorf("palavra hexadecimal inválida %q", linha)
		}
		palavras = append(palavras, uint32(x))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(palavras) == 0 {
		return nil, fmt.Errorf("adicione ao menos uma instrução")
	}
	return palavras, nil
}

func (s *servidor) programa(nome, custom string) (string, []uint32, error) {
	switch nome {
	case "alfabeto":
		return "Alfabeto / ANDN + VRAM", programas.Alfabeto, nil
	case "soma":
		return "Soma de vetor / 256 palavras", programas.SomaVetor, nil
	case "interrupcao":
		return "Interrupção por teclado", programas.InterrupcaoPrincipal, nil
	case "custom":
		p, err := interpretarPrograma(custom)
		if err != nil {
			return "Programa personalizado", nil, err
		}
		return "Programa personalizado", p, nil
	default:
		return "", nil, fmt.Errorf("programa desconhecido")
	}
}

func (s *servidor) estado(errExec error) respostaEstado {
	tela, errTela := video.Montar(s.sim.Mapa)
	if errTela != nil {
		tela = "Erro ao montar a tela: " + errTela.Error()
	}
	linha := fmt.Sprintf("endereço=%#x dados=%d controle=%s",
		s.sim.Barramento.Endereco, s.sim.Barramento.Dados, s.sim.Barramento.Controle.String())
	r := respostaEstado{
		Programa: s.nome, PC: s.sim.CPU.PC, Parou: s.sim.CPU.Parou,
		EmTratamento: s.sim.CPU.EmTratamento, PCSalvo: s.sim.CPU.PCSalvo,
		Passos: s.passos, Executando: s.executando, Registradores: s.sim.CPU.Regs,
		CacheHits: s.sim.Cache.Hits, CacheMisses: s.sim.Cache.Misses,
		Tela: tela, LinhaBarramento: linha,
	}
	if errExec != nil {
		r.Erro = errExec.Error()
	}
	return r
}

func escreverJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *servidor) reset(w http.ResponseWriter, r *http.Request) {
	var entrada struct {
		Programa string `json:"programa"`
		Custom   string `json:"custom"`
	}
	if err := json.NewDecoder(r.Body).Decode(&entrada); err != nil {
		escreverJSON(w, 400, map[string]string{"erro": "JSON inválido"})
		return
	}
	nome, programa, err := s.programa(entrada.Programa, entrada.Custom)
	if err != nil {
		escreverJSON(w, 400, map[string]string{"erro": err.Error()})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.executando {
		escreverJSON(w, http.StatusConflict, map[string]string{"erro": "A execução está em andamento"})
		return
	}
	s.sim, err = novoSimulador(entrada.Programa, programa)
	if err != nil {
		escreverJSON(w, 500, map[string]string{"erro": err.Error()})
		return
	}
	s.nome, s.passos = nome, 0
	escreverJSON(w, 200, s.estado(nil))
}

func (s *servidor) step(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.executando {
		escreverJSON(w, http.StatusConflict, map[string]string{"erro": "A execução está em andamento"})
		return
	}
	if s.sim == nil {
		escreverJSON(w, 409, map[string]string{"erro": "Nenhum programa carregado"})
		return
	}
	var err error
	if !s.sim.CPU.Parou {
		if s.nome == "Soma de vetor / 256 palavras" {
			err = s.avancarProximaSoma()
		} else {
			err = s.executarProximaInstrucao()
		}
	}
	if err == nil {
		err = s.mostrarResultadoSoma()
	}
	escreverJSON(w, 200, s.estado(err))
}

func (s *servidor) run(w http.ResponseWriter, r *http.Request) {
	var entrada struct {
		Limite int `json:"limite"`
	}
	_ = json.NewDecoder(r.Body).Decode(&entrada)
	if entrada.Limite <= 0 {
		entrada.Limite = 10000
	}
	if entrada.Limite > 250000 {
		entrada.Limite = 250000
	}
	s.mu.Lock()
	if s.sim == nil {
		s.mu.Unlock()
		escreverJSON(w, 409, map[string]string{"erro": "Nenhum programa carregado"})
		return
	}
	if s.executando {
		s.mu.Unlock()
		escreverJSON(w, http.StatusConflict, map[string]string{"erro": "O programa já está em execução"})
		return
	}
	s.executando = true
	s.mu.Unlock()

	for {
		s.mu.Lock()
		if s.sim.CPU.Parou {
			err := s.mostrarResultadoSoma()
			s.executando = false
			resposta := s.estado(err)
			s.mu.Unlock()
			escreverJSON(w, 200, resposta)
			return
		}
		if s.passos >= entrada.Limite {
			err := fmt.Errorf("limite de %d instruções atingido", entrada.Limite)
			s.executando = false
			resposta := s.estado(err)
			s.mu.Unlock()
			escreverJSON(w, 200, resposta)
			return
		}
		err := s.executarProximaInstrucao()
		if err != nil || s.sim.CPU.Parou {
			if err == nil {
				err = s.mostrarResultadoSoma()
			}
			s.executando = false
			resposta := s.estado(err)
			s.mu.Unlock()
			escreverJSON(w, 200, resposta)
			return
		}
		pausar := s.nome == "Interrupção por teclado"
		s.mu.Unlock()

		if pausar {
			time.Sleep(30 * time.Millisecond)
		}
	}
}

func (s *servidor) mostrarResultadoSoma() error {
	const nomeSoma = "Soma de vetor / 256 palavras"
	if s.nome != nomeSoma {
		return nil
	}

	resultado := strconv.FormatUint(uint64(s.sim.CPU.Regs[9]), 10)
	for posicao := len(resultado) - 3; posicao > 0; posicao -= 3 {
		resultado = resultado[:posicao] + "." + resultado[posicao:]
	}
	texto := fmt.Sprintf("Soma: %s", resultado)
	for coluna, caractere := range texto {
		endereco := uint32(video.Base + coluna*4)
		if err := s.sim.Mapa.Write32(endereco, uint32(caractere)); err != nil {
			return fmt.Errorf("ao exibir o resultado da soma na VRAM: %w", err)
		}
	}
	return nil
}

func (s *servidor) avancarProximaSoma() error {
	const nomeSoma = "Soma de vetor / 256 palavras"
	if s.nome != nomeSoma {
		return fmt.Errorf("o programa carregado não é a soma de vetor")
	}

	somaAnterior := s.sim.CPU.Regs[9]
	for !s.sim.CPU.Parou && s.sim.CPU.Regs[9] == somaAnterior {
		if err := s.sim.CPU.Step(); err != nil {
			return err
		}
		s.passos++
	}
	return nil
}

func (s *servidor) executarProximaInstrucao() error {
	var mensagem string
	if s.nome == "Programa personalizado" {
		inst, err := s.sim.Mapa.Read32(s.sim.CPU.PC)
		if err != nil {
			return err
		}
		mensagem = descreverADDI(inst, s.sim.CPU.Regs)
	}

	if err := s.sim.CPU.Step(); err != nil {
		return err
	}
	s.passos++
	if mensagem != "" {
		if err := escreverLinhaVRAM(s.sim, mensagem); err != nil {
			return fmt.Errorf("ao exibir a instrução personalizada: %w", err)
		}
	}
	return nil
}

func descreverADDI(inst uint32, registradores [32]uint32) string {
	if inst&0x7F != 0x13 || (inst>>12)&0x7 != 0 {
		return ""
	}

	rd := (inst >> 7) & 0x1F
	rs1 := (inst >> 15) & 0x1F
	imediato := int32(inst) >> 20
	resultado := uint32(int64(registradores[rs1]) + int64(imediato))
	if rs1 == 0 {
		switch {
		case imediato > 0:
			return fmt.Sprintf("Adicionado %d ao registrador x%d", imediato, rd)
		case imediato < 0:
			return fmt.Sprintf("Subtraido %d do registrador x%d", -imediato, rd)
		default:
			return fmt.Sprintf("Registrador x%d definido como 0", rd)
		}
	}
	return fmt.Sprintf("x%d (%d) + (%d) = x%d (%d)", rs1, registradores[rs1], imediato, rd, resultado)
}

func escreverLinhaVRAM(sim *simulador.Simulador, texto string) error {
	if len(texto) > video.Colunas {
		texto = texto[:video.Colunas]
	}
	for coluna := 0; coluna < video.Colunas; coluna++ {
		caractere := byte(' ')
		if coluna < len(texto) {
			caractere = texto[coluna]
		}
		endereco := uint32(video.Base + coluna*4)
		if err := sim.Mapa.Write32(endereco, uint32(caractere)); err != nil {
			return err
		}
	}
	return nil
}

func (s *servidor) key(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sim == nil {
		escreverJSON(w, 409, map[string]string{"erro": "Nenhum programa carregado"})
		return
	}
	s.sim.Teclado.Pressionar('i')
	escreverJSON(w, 200, s.estado(nil))
}

func (s *servidor) state(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sim == nil {
		escreverJSON(w, 200, respostaEstado{Programa: "Nenhum programa"})
		return
	}
	escreverJSON(w, 200, s.estado(nil))
}

func main() {
	s := &servidor{}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(assets)))
	mux.HandleFunc("/api/reset", s.reset)
	mux.HandleFunc("/api/step", s.step)
	mux.HandleFunc("/api/run", s.run)
	mux.HandleFunc("/api/key", s.key)
	mux.HandleFunc("/api/state", s.state)
	addr := "127.0.0.1:8080"
	log.Printf("Interface web em http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
