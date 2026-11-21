import type { StateCreator } from 'zustand';

export type ActionSlice<State, Keys extends keyof State> = StateCreator<State, [], [], Pick<State, Keys>>;
