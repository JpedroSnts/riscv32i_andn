package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"riscv/programas"
	"riscv/simulador"
	"riscv/video"
)

func TestMostrarResultadoSomaNaVRAM(t *testing.T) {
	sim, err := simulador.Novo(programas.SomaVetor)
	if err != nil {
		t.Fatalf("não foi possível criar o simulador: %v", err)
	}
	passos, err := sim.Executar(130000, 0, nil)
	if err != nil {
		t.Fatalf("não foi possível executar a soma: %v", err)
	}

	s := &servidor{
		sim:    sim,
		nome:   "Soma de vetor / 256 palavras",
		passos: passos,
	}
	if err := s.mostrarResultadoSoma(); err != nil {
		t.Fatalf("não foi possível mostrar a soma na VRAM: %v", err)
	}

	tela, err := video.Montar(sim.Mapa)
	if err != nil {
		t.Fatalf("não foi possível montar a tela: %v", err)
	}
	if !strings.Contains(tela, "Soma: 3.289.600") {
		t.Errorf("a tela não mostra a soma calculada:\n%s", tela)
	}
	if sim.CPU.Regs[9] != 3289600 || passos != 129432 {
		t.Errorf("resultado alterado: x9=%d, passos=%d", sim.CPU.Regs[9], passos)
	}
}

func TestStepSomaAtualizaTelaEmCadaElemento(t *testing.T) {
	sim, err := simulador.Novo(programas.SomaVetor)
	if err != nil {
		t.Fatalf("não foi possível criar o simulador: %v", err)
	}
	s := &servidor{sim: sim, nome: "Soma de vetor / 256 palavras"}

	for _, esperado := range []uint32{1, 3} {
		recorder := httptest.NewRecorder()
		s.step(recorder, httptest.NewRequest(http.MethodPost, "/api/step", nil))

		var resposta respostaEstado
		if err := json.NewDecoder(recorder.Body).Decode(&resposta); err != nil {
			t.Fatalf("resposta inválida do Step: %v", err)
		}
		if resposta.Registradores[9] != esperado {
			t.Fatalf("x9 = %d, esperado %d", resposta.Registradores[9], esperado)
		}
		resultado := strconv.FormatUint(uint64(esperado), 10)
		if !strings.Contains(resposta.Tela, "Soma: "+resultado) {
			t.Errorf("a tela não mostra a soma %d:\n%s", esperado, resposta.Tela)
		}
	}
}
