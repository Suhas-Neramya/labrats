#!/bin/sh
# Full benchmark queue, serial so latency numbers are not disturbed. Usage: ./run_all.sh
cd "$(dirname "$0")"
mkdir -p logs preds
r() { n=$1; shift; echo "== $n"; ./dock.sh python run_model.py "$@" > logs/$n.log 2>&1 || echo "FAILED $n"; }
r ramosh_int8 --kind tokcls --model Ramosh99/mixcode_pii_detector_v3 --mode int8 --name ramosh_xlmr
r tamil_exentai_fp32 --kind tokcls --model exentai/SriLankan_Tamil_NER --mode fp32 --name exentai_tamil
r tamil_exentai_int8 --kind tokcls --model exentai/SriLankan_Tamil_NER --mode int8 --name exentai_tamil
r indicner_fp32 --kind tokcls --model ai4bharat/IndicNER --mode fp32 --name indicner
r indicner_int8 --kind tokcls --model ai4bharat/IndicNER --mode int8 --name indicner
r minilm_fp32 --kind tokcls --model Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection --mode fp32 --name minilm_pii
r minilm_int8 --kind tokcls --model Negative-Star-Innovators/MiniLM-L6-finetuned-pii-detection --mode int8 --name minilm_pii
r piiranha_fp32 --kind tokcls --model iiiorg/piiranha-v1-detect-personal-information --mode fp32 --name piiranha_ref
r gliner_urchade --kind gliner --model urchade/gliner_multi_pii-v1 --mode fp32 --name gliner_multi_pii
r gliner_knowl_fp32 --kind gliner --model knowledgator/gliner-pii-base-v1.0 --mode fp32 --name gliner_knowledgator
r gliner_knowl_int8 --kind gliner --model knowledgator/gliner-pii-base-v1.0 --mode int8 --name gliner_knowledgator
r gliner_nullpii --kind gliner --model lBroth/nullpii --mode int8 --name gliner_nullpii
r gliner2_fastino --kind gliner2 --model fastino/gliner2-privacy-filter-PII-multi --mode fp32 --name gliner2_fastino
for m in PuxAI/PII-Binary-Filter PuxAI/PII-Binary-Filter-Hard-gretel-pii-ready PuxAI/PII-Binary-Filter-Extreme-Recall-Fix agentlans/multilingual-e5-small-pii-detector; do
  n=$(basename $m)
  r bin_${n}_fp32 --kind seqcls --model $m --mode fp32 --name $n
  r bin_${n}_int8 --kind seqcls --model $m --mode int8 --name $n
done
# our own binary classifiers (trained on data/train.jsonl, synthetic)
./dock.sh python train_binary.py --base intfloat/multilingual-e5-small --out /models/e5s --epochs 3 > logs/train_e5s.log 2>&1 || echo FAILED train_e5s
./dock.sh python train_embed_lr.py --out /models/labse_lr > logs/train_labse.log 2>&1 || echo FAILED train_labse
./dock.sh python train_binary.py --base xlm-roberta-base --out /models/xlmr --epochs 2 --max-len 64 > logs/train_xlmr.log 2>&1 || echo FAILED train_xlmr
for m in e5s xlmr; do
  r own_${m}_fp32 --kind seqcls --model /models/$m --mode fp32 --name own_$m
  r own_${m}_int8 --kind seqcls --model /models/$m --mode int8 --name own_$m
  ./dock.sh cat /models/$m/threshold.json > results/own_$m.threshold.json
done
r own_labse --kind embedlr --model /models/labse_lr --mode fp32 --name own_labse_lr
./dock.sh cat /models/labse_lr/threshold.json > results/own_labse.threshold.json
echo ALLDONE
