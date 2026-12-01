
# building releases

sh Docker/build_image.sh v0.1.???

# updating replease in 

sh cmd/dispatch/runpod/runpod_set_image.sh v0.1.???

# Running Jobs

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N1SKNSEC.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2ATGMLT.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2CCPBBS.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2MGUPNG.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2QAEBSP.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2SHNOMF.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2TTSXXX.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/N2XNRPMS.yaml PROD

python cmd/dispatch/runpod/run_request.py /app/runpod_arti $HOME/arti2/P2LBEBTI.yaml PROD
