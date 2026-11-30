package main

import (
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
