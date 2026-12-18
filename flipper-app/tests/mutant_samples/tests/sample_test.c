// The test of the sample app: it fails, with exit code 1, unless sample()
// gives 1.

int sample(void);

int main(void) {
    return sample() == 1 ? 0 : 1;
}
